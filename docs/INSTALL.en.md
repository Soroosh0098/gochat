# Install GoChat v1.12.0 on Linux

[راهنمای فارسی](INSTALL.fa.md)

GoChat is a self-hosted web messenger. Install it once on a Linux computer or
server, then open its address on your phone or computer. People on the same
network can chat and play games without installing any additional application.

**You do not need Docker, Node.js, Go, a separate database, a package mirror,
or Internet access on the destination server.** SQLite, the frontend, fonts,
icons, and installer are included in the executable. Users do need a working
network connection to your GoChat server.

## 1. Download the installer

Open [GoChat v1.12.0 on GitHub](https://github.com/Soroosh0098/gochat/releases/tag/v1.12.0)
on a computer that can access GitHub. Under **Assets**, download
`SHA256SUMS` and the executable for your server.

Run this on the Linux server to check its architecture:

```sh
uname -m
```

| Output | File to download |
| --- | --- |
| `x86_64` | `gochat-v1.12.0-linux-amd64.run` |
| `aarch64` | `gochat-v1.12.0-linux-arm64.run` |

These are Linux executables, not shell scripts. If the server has no Internet,
transfer both files by USB or SCP. Put them in the same directory on the
server, open a terminal there, and run:

```sh
sha256sum --ignore-missing -c SHA256SUMS
```

Your downloaded executable must be listed as **OK**. Stop if it is missing
from the output or the checksum does not match. Download the correct files
again from the official release.

The examples below use AMD64. If your server is ARM64, use the ARM64 filename
in every command instead.

## 2. Install as a service

This option requires Linux running **systemd** and root (or sudo) access. It
creates a restricted service that starts automatically when the server boots.

```sh
chmod +x gochat-v1.12.0-linux-amd64.run
sudo ./gochat-v1.12.0-linux-amd64.run install
```

The installer proposes an address based on a detected server IP, usually
port 8080. Enter the exact address that your users will open in their
browsers, including the port when it is not standard. Do not add a trailing
slash or other path. It asks for confirmation if you choose HTTP.

If you already installed GoChat, read the [upgrade instructions](#6-update-gochat)
instead of reinstalling. The installer will not overwrite an existing
installation, service, or nonempty data directory.

### Choose the right network mode

Choose **one** of these alternatives if you prefer an explicit command to the
interactive installation above. Run `chmod +x` first as shown above.

**A. Trusted private network (HTTP)**

For example, if the server's private IP address is `192.168.1.10`:

```sh
sudo ./gochat-v1.12.0-linux-amd64.run install --yes --origin http://192.168.1.10:8080
```

Replace the example IP with your real private IP. On another device connected
to your trusted network, open `http://192.168.1.10:8080`.

Allow inbound TCP port 8080 in your firewall only from the trusted private
network. Do not forward this port on your router or expose HTTP to the
Internet. **HTTP does not protect passwords, files, or messages in transit.**
For any new remote chat messaging, use HTTPS instead. Browser encryption
features, microphone recording, and PWA installation need a secure browser
context (HTTPS or localhost); they are unavailable on ordinary remote HTTP.

**B. Internet access using an existing HTTPS reverse proxy (recommended)**

If you already run an HTTPS reverse proxy such as Caddy on the same machine,
configure GoChat to use your actual public hostname:

```sh
sudo ./gochat-v1.12.0-linux-amd64.run install --yes --origin https://chat.example.com
```

Replace `chat.example.com` with your own hostname. GoChat defaults to
`127.0.0.1:8080` behind the proxy. The installer does **not** set up Caddy,
DNS, certificates, or the firewall.

For Caddy, add a matching site to your existing configuration:

```caddyfile
chat.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

Validate and reload your proxy using its normal administrative procedure.
The hostname must resolve to the server for users, and HTTPS must present a
certificate trusted by their devices. Other proxies must support WebSocket
connections. Only expose the proxy's HTTPS port (typically TCP 443, and port
80 if needed by your proxy); do not expose GoChat's backend port publicly.
If the proxy runs in a container or on a different host, use a reachable
backend address restricted to the proxy, not the public Internet.

**C. Direct HTTPS using a certificate you already have**

You can also run GoChat without a separate proxy if you supply a matching
certificate and private key in PEM format:

```sh
sudo ./gochat-v1.12.0-linux-amd64.run install --yes   --origin https://chat.example.com   --tls-cert /path/to/fullchain.pem   --tls-key /path/to/privkey.pem
```

Replace the hostname and both file paths. The default HTTPS port is 443 and
must not already be in use. Certificates must match the hostname and be
trusted by users' browsers. Allow the chosen HTTPS port through the
appropriate firewall. The installer copies the certificate and key into
protected files in `/etc/gochat/`; it does not obtain, renew, or contact a CA
for certificates. Plan certificate renewal separately, update those copies
securely, and restart GoChat before the certificate expires.

## 3. Create the first account and invite users

When installation finishes, GoChat checks its local health and prints
**Open:** and **First-run setup token:**. In HTTPS proxy mode you must
also complete the proxy configuration before the public address works.

1. Open that URL in your browser and choose the first-run account setup.
2. Enter your display name, username, a strong password of at least 12
   characters, and the token printed by the installer.
3. This creates the server's owner account. Keep the token and owner password
   private. The setup token is not an invitation and cannot create another
   owner after the first account exists.
4. Sign in, open **Settings**, and select **Create invitation**. Share the
   single-use invitation token and server URL privately with the person you
   want to invite. Each token expires after 48 hours.
5. The invited person opens your URL, selects **Have an invitation?**, enters
   their own account details, and uses the invitation token.

In HTTPS mode, users can choose their browser's **Install app** or **Add to
home screen** option where supported. This is optional; the normal browser
also works. New direct and group messages require end-to-end encryption
(preview, not independently audited). Automatic device trust is not independent
identity verification. Existing conversations migrate without deleting their
history, but old plaintext remains server-readable. Remote HTTP cannot send
new messages/files. Use HTTPS, update older clients, and make a recoverable
backup before upgrading.

## 4. Optional: run without root or systemd

If you just want to try GoChat or cannot install a service, run the same
verified executable in a normal terminal:

```sh
chmod +x gochat-v1.12.0-linux-amd64.run
./gochat-v1.12.0-linux-amd64.run run --origin http://localhost:8080 --data-dir ./data
```

Open `http://localhost:8080` on that computer. The setup token is printed in
the terminal. To enable access on a trusted LAN, replace localhost with the
server's actual private IP and follow the HTTP safety advice above.

Press Ctrl+C to stop the server. It is not a service, so starting it after a
reboot is your responsibility. Run it again from the same directory using the
same `--data-dir` to keep accounts and chats. For a database that already
has an owner, a newly printed setup token is not needed. Never run two
GoChat processes against the same data directory.

## 5. Check status and make backups

For an installer-managed service:

```sh
sudo systemctl status gochat --no-pager
sudo journalctl -u gochat -n 50 --no-pager
/usr/local/lib/gochat/gochat version
```

After a configuration or certificate change, restart the service:

```sh
sudo systemctl restart gochat
```

You can check the server's health by opening its URL followed by
`/healthz`; for example, `http://192.168.1.10:8080/healthz`. A healthy
server returns JSON with `"status":"ok"` and its version.

Make a verified database snapshot before an update or any removal. The
owner's **Server administration** interface includes backup controls. To
make your own separate protected snapshot from the terminal:

```sh
sudo install -d -m 700 /var/backups/gochat
sudo /usr/local/lib/gochat/gochat backup \
  --data-dir /var/lib/gochat \
  --out /var/backups/gochat/manual-$(date +%Y%m%d-%H%M%S).sqlite
```

The command creates a new file and prints its filename after verifying it.
Store a copy securely on another device. For more verification or recovery
instructions, see the [README](../README.md#owner-administration-and-operator-maintenance-v04).
Do not simply copy the live SQLite database without its WAL file. Backups
contain sensitive account and message data; restrict access and encrypt them
at rest. They do not restore users' browser-held encryption private keys.

## 6. Update GoChat

Download and verify the executable for the newer version and correct
architecture as in step 1. If your current service was installed with
GoChat's offline installer and you are upgrading to v1.12.0, run:

```sh
chmod +x gochat-v1.12.0-linux-amd64.run
sudo ./gochat-v1.12.0-linux-amd64.run upgrade
```

Confirm the prompt and allow a brief service interruption. The upgrade
preserves the configuration and data, verifies a database snapshot and saves
the prior executable in `/var/backups/gochat/`, checks the new service's
health, and attempts to restart the previous binary if startup fails. Check
status afterward. An upgrade requires the current service to be running and
healthy; it refuses to downgrade or overwrite a manually managed installation.

For an existing manually managed service or Docker deployment, keep using
its own deployment procedure. Do **not** run the offline installer over it.
For portable mode, first stop the process, make a verified backup, then run
the replacement executable with the same data directory.

## 7. Stop or remove GoChat safely

To temporarily stop a service and prevent it starting automatically:

```sh
sudo systemctl disable --now gochat
```

This does not delete accounts, messages, or files. To resume it:

```sh
sudo systemctl enable --now gochat
```

There is no automatic uninstall command in this release. Before permanently
removing anything, verify an independent database backup and review these
installer-owned locations:

| Location | Role |
| --- | --- |
| `/usr/local/lib/gochat/gochat` | Executable |
| `/etc/systemd/system/gochat.service` | systemd service |
| `/etc/gochat/` | Configuration and any copied TLS credentials |
| `/var/lib/gochat` | Live persistent data, including the database |
| `/var/backups/gochat` | Operator and upgrade backups |

**Deleting the live data or backups can permanently destroy users' data.**
Do not remove the data directory as part of routine maintenance. Keep
configuration and data secure; the installer deliberately refuses to adopt
existing data or configuration. If you also remove an externally managed
proxy route, remove only the GoChat-specific configuration.

## Quick troubleshooting

| What you see | Check |
| --- | --- |
| Permission denied / executable will not run | Run `chmod +x`. Check the architecture with `uname -m`. |
| systemd unavailable | Use portable mode, or install on a Linux host running systemd. |
| Listen address unavailable | The port is already in use. Pick an unused port and include it in the origin, or for proxy mode use `--listen 127.0.0.1:8081` and the corresponding proxy target. Do not stop unrelated services. |
| Website does not open | Check `systemctl status gochat`, firewall, hostname/IP and port. With a proxy, check its routing and certificate. |
| Login or secure features unavailable | Open the exact configured URL, not a different alias or port. For voice, encryption and installable PWA use trusted HTTPS or localhost. |
| Existing installation detected | Do not delete the database. Use the update instructions for its installation type. |

For a service error, the latest `journalctl` messages are usually the fastest
way to find the cause. Never post passwords, setup/invitation tokens, private
keys, database backups, or unredacted logs in a public GitHub issue.

### Automatic backups and rollback (v1.0 and later)

In Server administration → Backups, choose an interval or disable automatic
snapshots, and the number of automatic copies to retain. The default is daily,
seven copies, starting after 24 hours. Manual backups are never pruned by
this setting. Downloading private backups is not exposed in the web panel;
copy them securely from the host and periodically test an offline restore.

For an installer-managed upgrade completed with v1.0 or later, the installed
binary records a verified upgrade manifest. To revert only the executable:

```bash
sudo /usr/local/lib/gochat/gochat rollback
```

This first makes a verified snapshot of the current data and preserves the
live database. It may make newer features unavailable. It is not a database
restore. Custom service installations require the operator's own release and
rollback workflow.
