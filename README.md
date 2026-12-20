# FTP Bridge 1.1.0 for Nextcloud

Users access their Nextcloud files through a TLS-enabled FTP client. The root of the connection matches the "Files" section, including shared folders accessible to the user. After a successful transfer, refresh the file list in the other client. Access uses a single storage system, without background synchronization or running `occ files:scan`.

The PHP app in Nextcloud 32 and 33 provides settings, an OCS API, and checks for the deletion of empty directories. A separate Go service accepts FTPS connections and makes WebDAV requests on behalf of the user. It can run on a different server. It does not require access to the Nextcloud data directory or database.

## Installing from the archive on Linux

Run the commands below from the extracted release directory. OpenRC and the system instance of systemd version 250 or later are supported. After Step 1, follow Section 2 for systemd or Section 3 for OpenRC, then proceed to Section 4. Substitute your own Nextcloud directory and web server account in the commands. To install from source, first run `make release` and extract the archive from `dist/`.

### 1. Install the app

Copy only the nested `ftpbridge` folder into the apps directory specified in `apps_paths`. The following example assumes a new installation with a `custom_apps` directory:

```sh
NC=/var/www/nextcloud
sudo cp -R ftpbridge "$NC/custom_apps/"
sudo chown -R www-data:www-data "$NC/custom_apps/ftpbridge"
sudo -u www-data php "$NC/occ" app:enable ftpbridge
```

In a cluster, install the app on all web nodes. By default, FTP access is disabled at both levels.

### 2. Installation with systemd

Choose `amd64` for x86-64 or `arm64` for AArch64. Prepare a valid certificate with its chain and a private key in PEM format for the FTPS DNS name. Replace both `/path/to/...` paths in the example.

```sh
sudo install -m 0755 bin/ftpbridge-linux-amd64 /usr/local/bin/ftpbridge
sudo install -d -m 0700 /etc/ftpbridge
sudo install -m 0600 /path/to/fullchain.pem /etc/ftpbridge/fullchain.pem
sudo install -m 0600 /path/to/privkey.pem /etc/ftpbridge/privkey.pem
sudo install -m 0600 deploy/ftpbridge.env /etc/ftpbridge/ftpbridge.env
sudo install -m 0644 deploy/ftpbridge.service /etc/systemd/system/
sudoedit /etc/ftpbridge/ftpbridge.env
```

- Set `NEXTCLOUD_URL` to the direct HTTPS URL of the installation, such as `https://cloud.example.org/nextcloud`, without `index.php` or `remote.php`. The gateway validates the certificate against the system trust store. HTTP is permitted only for loopback IP addresses, such as `http://127.0.0.1:9081`.
- `EXPLICIT=:2121` accepts FTP with a mandatory upgrade to TLS using the `AUTH TLS` command. `IMPLICIT=:2990` starts TLS immediately. An empty value disables the corresponding listener. At least one must remain enabled. For the standard external ports 21 and 990, you can configure forwarding to 2121 and 2990.
- Allow incoming TCP connections through the firewall for the selected ports and the passive range `PASSIVE_MIN`–`PASSIVE_MAX` (50050–50149). Behind NAT, specify the public IPv4 address in `PUBLIC_IP` and forward the passive ports without changing their numbers. The service opens passive ports on all interfaces. The control and data connections must originate from the same client IP address. A regular HTTP proxy cannot handle FTPS.
- Set `MAX_UPLOAD` in bytes per file and `MAX_CLIENTS` as the total number of sessions. Their default values are 10 GiB and 64, respectively. Allocate space for concurrent uploads in `/var/cache/ftpbridge`. A separate volume with a quota and encryption is recommended.
- Forward the `Authorization`, `OCS-APIRequest`, `If-Match`, `If-None-Match`, `X-FTPBridge-RMD`, and `Destination` headers to Nextcloud. Configure the web server's request size limit and timeouts to accommodate uploading an entire file in a single PUT request. Disable caching of OCS and WebDAV responses in the proxy. Check connection rate limiting at the network perimeter. Nextcloud sees the gateway's IP address.

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now ftpbridge
sudo systemctl status ftpbridge
```

After replacing the certificate, key, or settings, restart the service with `sudo systemctl restart ftpbridge` when no transfers are active. For manual startup, see `bin/ftpbridge-linux-amd64 -help`. The certificate and key are not included in the archive.

### 3. Installation with OpenRC

Tested in an Alpine Linux 3.22 container with OpenRC 0.62.6. Run the commands as root from the root of the extracted release. For ARM64, replace `amd64` with `arm64`. An FTPS certificate is required before starting the service, including when the additional anonymous port is enabled. The example uses Alpine commands to create a system group and user. Skip those two lines if they already exist.

```sh
addgroup -S ftpbridge
adduser -S -D -H -s /sbin/nologin -G ftpbridge ftpbridge
install -d -m 0755 /usr/local/bin
install -m 0755 bin/ftpbridge-linux-amd64 /usr/local/bin/ftpbridge
install -d -o root -g ftpbridge -m 0750 /etc/ftpbridge
install -o root -g ftpbridge -m 0640 /path/to/fullchain.pem /etc/ftpbridge/fullchain.pem
install -o root -g ftpbridge -m 0640 /path/to/privkey.pem /etc/ftpbridge/privkey.pem
install -m 0755 deploy/openrc/ftpbridge /etc/init.d/ftpbridge
install -m 0600 deploy/ftpbridge.env /etc/conf.d/ftpbridge
vi /etc/conf.d/ftpbridge
rc-update add ftpbridge default
rc-service ftpbridge start
rc-service ftpbridge status
```

Make sure to set `NEXTCLOUD_URL` in `/etc/conf.d/ftpbridge`. Address, network, and quota settings are described in Section 2. The configuration is executed as shell code, so only root should be allowed to modify it. The script creates the temporary files directory, runs the service as `ftpbridge`, and sends diagnostic messages to syslog via `logger`. After updating the certificate or configuration, use `rc-service ftpbridge restart`.

### 4. Enable access in Nextcloud

1. Open **Administration → Security → FTP Bridge**. Specify the address and ports accessible to clients, then select "Read and write" or "Read only". Setting a port to zero blocks login and subsequent operations in that mode through the API. The web form does not change network socket settings.
2. Each user opens **Personal settings → Security → FTP Bridge** and selects their own mode. The more restrictive of the two modes applies. Nextcloud's own permissions also apply.
3. In the "Devices & sessions" section, create a separate app password with file access. In the FTP client, enter the Nextcloud username used for that password and the app password itself. Select passive mode, explicit or implicit TLS, and data protection using `PROT P`. Verify the certificate name and chain.
4. To test the setup, upload a file via FTPS, open it in "Files", edit it in Nextcloud, and download it via FTPS. To revoke access, delete the password in "Devices & sessions" or disable FTP access.

The app password also grants access to Nextcloud's built-in APIs. FTP Bridge restrictions apply only at the gateway. The gateway stores the password in memory for the duration of the session. Do not put it in a URL, log, or command-line arguments.

### 5. Optional anonymous FTP without TLS

Anonymous access is disabled by default. Enable it only for data that can be published to everyone with network access to the port. File contents, names, commands, and responses are transmitted in plaintext and can be intercepted or modified. For an internal network, restrict source addresses in the firewall.

1. Create a separate folder in Nextcloud and a public link to it without a password, with read-only access and downloads permitted. For a link such as `https://cloud.example.org/s/AbC123xyz`, put only `AbC123xyz` in the token file. Do not use a user password or app password here. Restrict access to web server logs, as public WebDAV request URLs contain the token.
2. **OpenRC**. Save the token in `/etc/ftpbridge/share.token` with ownership set to `root:ftpbridge` and permissions set to `0640`. In `/etc/conf.d/ftpbridge`, set, for example, `ANONYMOUS=:2122`. Run `rc-service ftpbridge restart`.
3. **systemd**. Save the token in `/etc/ftpbridge/share.token` with ownership set to `root:root` and permissions set to `0600`. Set `ANONYMOUS=:2122` in `/etc/ftpbridge/ftpbridge.env`. For systemd only, install the additional configuration and restart the service using the following commands.

```sh
sudo install -D -m 0644 deploy/anonymous.conf /etc/systemd/system/ftpbridge.service.d/anonymous.conf
sudo systemctl daemon-reload
sudo systemctl restart ftpbridge
```

4. **For both installation options**, allow the selected TCP port and passive range, then open "Security → FTP Bridge" in Nextcloud administration settings. Enable server-wide access, enter the external port in the "Anonymous FTP without TLS" field, and save. This port must be different from the FTPS ports. Users' personal settings do not affect the public folder.
5. In the client, select plain FTP, passive mode, and anonymous login. The following example tests the connection with curl:

```sh
curl --fail --list-only ftp://ftp.example.org:2122/
```

The gateway accepts only the username `anonymous`. FTP clients usually send a PASS command even for anonymous login. An empty value and the placeholder values `anonymous@`, `anonymous`, `ftp@example.com`, and `anonymous@example.com` are accepted. They are not validated as credentials and are not sent to Nextcloud. Do not enter your personal email address, password, or 2FA code. A client may send data on its own before the server rejects it, so always require FTPS without falling back to plain FTP when signing in with a personal account.

Guests can see only the specified folder, list its contents, and download files. The gateway blocks all changes even if the link grants broader permissions. Availability is checked at login and before operations. To disable access, set the port in the form to 0 or revoke the link. A client download that has already started may complete. To close the port itself, clear `ANONYMOUS` and restart the service. With systemd, before deleting the token file, also remove `anonymous.conf` and run `systemctl daemon-reload`.

For direct startup, use the additional flags `-anonymous=:2122 -share-file=/etc/ftpbridge/share.token`. When upgrading from 1.0.0, replace the app and binary, update the service script, preserve your own settings, and run `php occ upgrade` as the web server user. Existing settings do not automatically open the anonymous port.

## Protocol and limitations

- TLS 1.2 and 1.3 for both FTPS channels. Passive mode only (PASV/EPSV). Active mode is disabled. Account access requires FTPS. 2FA login is performed in Nextcloud, while the FTPS client uses a separate app password. Interactive one-time code verification over FTP is not supported.
- The following commands are supported: LIST, NLST, MLSD, CWD, SIZE, MDTM, RETR, REST for downloads when HTTP Range is supported, STOR, MKD, RNFR/RNTO, DELE, and RMD for empty directories. Names use UTF-8. Contents are transferred without line-ending conversion. APPE, resuming uploads with REST/STOR, and renaming over an existing file are disabled.
- Before each file operation, the gateway requests authorization from Nextcloud again. Permission changes during a download do not interrupt a stream that has already started. Changes become visible to other clients after an operation completes successfully.
- During STOR, the service writes to a private temporary file, immediately unlinks it from the directory, and rechecks permissions after receiving the file. It then performs a PUT request with an ETag-based condition or `If-None-Match: *`. A transfer failure, an exceeded limit, or a rejection from Nextcloud results in an FTP error. Success is confirmed by a 226 response. The client must wait for this response, especially when transferring large files. FTP does not communicate the expected STOR length, so a clean stream closure before the entire file has been sent is indistinguishable from successfully uploading a shorter file.
- Before deleting a folder, its contents are checked both by the gateway and by the Nextcloud handler. File deletion, the trash bin, locks, sharing permissions, quotas, and file versions depend on the Nextcloud configuration and storage type.
- Time limits are 30 seconds to establish a data connection, 300 seconds of idle time on the control connection, 2 hours per HTTP request, and 90 seconds to wait for response headers. PROPFIND responses are limited to 64 MiB.

## OCS API

The base path is `/ocs/v2.php/apps/ftpbridge/api/v1`. Append `?format=json` and include the `OCS-APIRequest: true` header. Use HTTPS and HTTP Basic authentication with an app password for all requests except the public GET /anonymous check. Send PUT request bodies as JSON with `Content-Type: application/json`. The result is in `ocs.data`.

| Method and path | Permissions and data |
|---|---|
| GET /admin | Server settings, accessible to administrators |
| PUT /admin | The administrator sends all fields: `{"mode":"write","host":"ftp.example.org","explicit":2121,"implicit":2990,"anonymous":0}` |
| GET /anonymous | Public mode check without credentials. Returns only `{"mode":"read"}` or HTTP 403. |
| GET /personal | Returns `uid`, the `server` settings, the selected `mode`, and the resulting `effective` mode |
| PUT /personal | The current user sends `{"mode":"read"}` |
| GET /access?tls=explicit&format=json | The gateway receives `uid` and the resulting `mode`. For the other mode, specify `tls=implicit`. A valid app password with file access is required |

If the `anonymous` field is omitted from PUT /admin, its value is reset to 0. The `off`, `read`, and `write` modes mean disabled, read-only, and read/write, respectively. The following example tests access with an interactive app password prompt:

```sh
curl --user alice -H 'OCS-APIRequest: true' \
  'https://cloud.example.org/ocs/v2.php/apps/ftpbridge/api/v1/access?tls=explicit&format=json'
```

## Testing and building

The gateway source code is located in `gateway/`. Building requires Go 1.26 with toolchain version selection enabled, GNU Make, and tar. Running `make test` also requires PHP CLI and a C compiler for the Go race detector.

The `tests/integration.py` integration test is intended for a **separate test installation** with the "File sharing" app enabled, an administrator, a second regular user, and the gateway running. It temporarily changes global settings, creates files, and creates a share. Running the test requires Python 3.11+ and requests. Set the environment variables `NC_URL`, `NC_ADMIN`, `NC_ADMIN_TOKEN`, `NC_USER`, `NC_USER_TOKEN`, `FTP_HOST`, `FTP_EXPLICIT`, and `FTP_IMPLICIT`. For a local certificate authority, specify the certificate path in `FTP_CA`. If `NC_USER_PASSWORD` is set, the test verifies that login with the main account password is rejected. Run `python3 tests/integration.py`.

For the `python3 tests/anonymous.py` test, additionally set the port in `FTP_GUEST` and configure the gateway to use a public test folder containing only the file `public.txt`. Run the two tests one at a time.

Licensed under AGPL-3.0-only. The distribution terms for dependencies are included in `licenses/`.
