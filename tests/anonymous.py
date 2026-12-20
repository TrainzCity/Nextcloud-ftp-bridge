"""Test a disposable instance with a single public.txt in the shared directory."""
import ftplib
import io
import os

from integration import admin, api, denied, download, host, server


def plain():
    c = ftplib.FTP(timeout=20)
    c.connect(host, int(os.environ["FTP_GUEST"]))
    return c


def refuse(command, *before):
    c = plain()
    try:
        for pre in before:
            c.sendcmd(pre)
        denied(c.sendcmd, command)
    finally:
        c.close()


def check():
    enabled = dict(server, anonymous=int(os.environ["FTP_GUEST"]))
    previous = api(admin, "admin")
    try:
        api(admin, "admin", dict(server, anonymous=server["explicit"]), status=400)
        api(admin, "admin", enabled)
        refuse("USER tester")
        refuse("PASS dummy")
        refuse("PASS 123456", "USER anonymous")
        refuse("PASS dummy", "USER anonymous")
        refuse("ACCT 123456", "USER anonymous")
        refuse("AUTH TLS")
        with plain() as c:
            c.login()
            assert c.nlst() == ["public.txt"]
            data = download(c, "public.txt")
            denied(c.storbinary, "STOR public.txt", io.BytesIO(b"denied"))
            denied(c.mkd, "denied")
            denied(c.rename, "public.txt", "private.txt")
            denied(c.delete, "public.txt")
            assert download(c, "public.txt") == data
            api(admin, "admin", dict(enabled, anonymous=0))
            denied(c.size, "public.txt")
        refuse("PASS anonymous@", "USER anonymous")
        api(admin, "admin", dict(enabled, mode="off"))
        refuse("PASS anonymous@", "USER anonymous")
    finally:
        api(admin, "admin", previous)
    print("Anonymous FTP OK")


if __name__ == "__main__":
    check()
