"""Run only on a disposable Nextcloud. Requires Python 3.11+ and requests."""
import ftplib
import io
import os
import ssl
import uuid
from urllib.parse import quote

import requests

base = os.environ["NC_URL"].rstrip("/")
admin = (os.environ["NC_ADMIN"], os.environ["NC_ADMIN_TOKEN"])
user = (os.environ["NC_USER"], os.environ["NC_USER_TOKEN"])
host = os.getenv("FTP_HOST", "127.0.0.1")
explicit = int(os.getenv("FTP_EXPLICIT", "2121"))
implicit = int(os.getenv("FTP_IMPLICIT", "2990"))
ctx = ssl.create_default_context(cafile=os.getenv("FTP_CA"))
server = dict(mode="write", host=host, explicit=explicit, implicit=implicit)


def api(auth, route, body=None, status=200):
    r = requests.request("GET" if body is None else "PUT",
                         f"{base}/ocs/v2.php/apps/ftpbridge/api/v1/{route}?format=json",
                         headers={"OCS-APIRequest": "true"}, json=body, auth=auth, timeout=30)
    assert r.status_code == status, (route, r.status_code)
    if status == 200:
        return r.json()["ocs"]["data"]


class Implicit(ftplib.FTP_TLS):
    def getresp(self):
        # FTP.connect reads the welcome message before FTP_TLS.login.
        if not isinstance(self.sock, ssl.SSLSocket):
            self.file.close()
            self.sock = self.context.wrap_socket(self.sock, server_hostname=self.host)
            self.file = self.sock.makefile("r", encoding=self.encoding)
        return super().getresp()


def connect(cls, auth=user):
    c = cls(context=ctx, timeout=30)
    try:
        c.connect(host, implicit if cls is Implicit else explicit)
        c.login(*auth)
        c.prot_p()
        return c
    except Exception:
        c.close()
        raise


def denied(fn, *args):
    try:
        fn(*args)
    except (ftplib.error_perm, ftplib.error_temp):
        return
    raise AssertionError(f"Expected FTP refusal from {fn.__name__}")


def dav(method, name, data=None, headers=None, status=None):
    url = f"{base}/remote.php/dav/files/{quote(uid)}/{quote(name)}"
    r = requests.request(method, url, auth=user, data=data, headers=headers, timeout=30)
    if status:
        assert r.status_code == status, (method, r.status_code)
    else:
        r.raise_for_status()
    return r.content


def download(c, name, offset=0):
    out = io.BytesIO()
    c.retrbinary("RETR " + name, out.write, rest=offset or None)
    return out.getvalue()


def exercise(cls):
    folder = "FTPS-" + uuid.uuid4().hex
    name = "Пример #1 + 25%.bin"
    target = folder + "/" + name
    blob = bytes(range(256)) * 300
    with connect(cls) as c:
        c.mkd(folder)
        c.cwd(folder)
        c.storbinary("STOR " + name, io.BytesIO(blob))
        assert dav("GET", target) == blob
        assert name in c.nlst()
        assert dict(c.mlsd())[name]["size"] == str(len(blob))
        assert download(c, name, 123) == blob[123:]
        denied(c.rmd, "/" + folder)
        denied(c.delete, "/" + folder)
        dav("PUT", target, b"web")
        assert download(c, name) == b"web"
        c.storbinary("STOR " + name, io.BytesIO(b"overwrite"))
        assert dav("GET", target) == b"overwrite"
        # Simulate a concurrent WebDAV change while FTPS has an upload open.
        with c.transfercmd("STOR " + name) as conn:
            conn.sendall(b"conflicting version")
            dav("PUT", target, b"newer")
            conn.unwrap().close()
        denied(c.voidresp)
        assert dav("GET", target) == b"newer"
        c.rename(name, "renamed")
        c.storbinary("STOR empty", io.BytesIO())
        assert dav("GET", folder + "/empty") == b""
        c.delete("empty")
        api(admin, "admin", dict(server, mode="read"))
        denied(c.delete, "renamed")
        assert download(c, "renamed") == b"newer"
        api(admin, "admin", server)
        api(user, "personal", {"mode": "read"})
        denied(c.mkd, "forbidden")
        denied(c.storbinary, "STOR renamed", io.BytesIO(blob))
        api(user, "personal", {"mode": "write"})
        c.delete("renamed")
        c.cwd("/")
        dav("DELETE", folder, headers={"X-FTPBridge-RMD": '"stale"'}, status=403)
        c.rmd(folder)
        api(user, "personal", {"mode": "off"})
        denied(c.mkd, folder)
        api(user, "personal", {"mode": "write"})
    print(cls.__name__, "OK")


def shared_file():
    name = 'shared-' + uuid.uuid4().hex + '.txt'
    owner = api(admin, "personal")["uid"]
    owner_url = f"{base}/remote.php/dav/files/{quote(owner)}/{name}"
    requests.put(owner_url, data=b"shared", auth=admin, timeout=30).raise_for_status()
    try:
        r = requests.post(f"{base}/ocs/v2.php/apps/files_sharing/api/v1/shares?format=json",
                          headers={"OCS-APIRequest": "true"}, auth=admin, timeout=30,
                          data={"path": "/" + name, "shareType": 0, "shareWith": uid, "permissions": 1})
        r.raise_for_status()
        with connect(ftplib.FTP_TLS) as c:
            assert download(c, name) == b"shared"
            denied(c.storbinary, "STOR " + name, io.BytesIO(b"blocked"))
            assert requests.get(owner_url, auth=admin, timeout=30).content == b"shared"
    finally:
        requests.delete(owner_url, auth=admin, timeout=30).raise_for_status()
    print("Read-only share OK")


if __name__ == "__main__":
    previous = api(admin, "admin")
    personal = api(user, "personal")
    uid = personal["uid"]
    try:
        api(user, "admin", server, status=403)
        api(admin, "admin", dict(server, implicit=explicit), status=400)
        api(admin, "admin", dict(server, implicit=0))
        api(user, "personal", {"mode": "write"})
        denied(connect, Implicit)
        api(admin, "admin", server)
        with ftplib.FTP(timeout=10) as plain:
            plain.connect(host, explicit)
            denied(plain.sendcmd, "USER tester")
        if "NC_USER_PASSWORD" in os.environ:
            denied(connect, ftplib.FTP_TLS, (user[0], os.environ["NC_USER_PASSWORD"]))
        shared_file()
        for mode in (ftplib.FTP_TLS, Implicit):
            exercise(mode)
    finally:
        api(user, "personal", {"mode": personal["mode"]})
        api(admin, "admin", previous)
