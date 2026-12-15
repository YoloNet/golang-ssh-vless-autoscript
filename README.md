# YoloNet Xray VPN manager

Go-based, single-server management for [Xray-core](https://github.com/XTLS/Xray-core). It generates Xray inbounds and manages VPN accounts, credentials, and expiry from a root-only state file. It targets current Ubuntu LTS and Debian stable releases with systemd.

## What it supports

- Multiple independently configured ports for VLESS, VMess, and Trojan.
- TCP, WebSocket, and HTTPUpgrade transports with TLS or without TLS.
- VLESS Reality and the current `xtls-rprx-vision` flow. The old XTLS protocol/flow names are obsolete in current Xray; use Vision instead.
- Add, rename, reset credentials, delete, list, and set an expiry date for users.
- A daily systemd expiry check that removes expired users from the active Xray configuration.

The initial configuration uses port 443 for VLESS+TLS, port 80 for VMess without TLS, and additional ports 8443 (VMess+WebSocket+TLS), 2053 (VLESS+Reality), and 2083 (VLESS+HTTPUpgrade+TLS). VMess encrypts its payload, but the port 80 connection does not have TLS protection. Each service needs its own listening port; this manager intentionally rejects port collisions. You can add or remove service profiles at any time.

## Deploy on Ubuntu or Debian

Use a fresh server with a public IPv4 address, a DNS name pointing to it, and SSH access. The generated listeners bind IPv4 (`0.0.0.0`) by default. Allow inbound TCP ports you configure (including 80/443) in both the cloud firewall and the host firewall. Commands below run as root where indicated.

### One-click install

Use a fresh Ubuntu/Debian VPS with a public IPv4 address and systemd. Before installing:

1. Point a DNS A record (for example `vpn.example.com`) at the VPS.
2. Make sure inbound TCP port 80 is allowed and currently free; Certbot uses it to issue the TLS certificate. The installer checks the port and stops with an error if another service is listening.
3. Choose an email address for Let's Encrypt certificate notices and a reachable external Reality target. Enter `host:port`, a hostname (the installer adds port 443), or just a port (the installer uses `www.example.org` as a test target). For a real deployment, provide a suitable external `host:port` rather than relying on the test default.

Download and inspect the shell installer before running it:

```sh
curl -fsSLo /tmp/yolonet-install.sh \
  https://raw.githubusercontent.com/YoloNet/golang-ssh-vless-autoscript/main/scripts/one-click-install.sh
cat /tmp/yolonet-install.sh
```

Run interactively as root; it asks for the VPN domain, Let's Encrypt email, Reality target, and initial VPN username (blank username defaults to `admin`):

```sh
sudo bash /tmp/yolonet-install.sh
```

Or provide the values in this order: `<domain> <letsencrypt-email> <reality-host:port> <initial-username>`:

```sh
sudo bash /tmp/yolonet-install.sh vpn.example.com admin@example.com www.example.org:443 alice
```

The installer installs the required packages (Go, Git, Certbot, and networking tools), installs the official Xray-core release, clones the project to `/opt/yolonet-vpn`, obtains and installs the TLS certificate, generates Reality keys, builds the manager, creates the initial VPN user, installs systemd services/expiry timer and Certbot renewal hooks, then starts Xray. Keep the terminal open until it finishes. It prints the initial user's UUID/password, the Reality public key, and the short ID; save these securely for client setup. The Reality private key is kept in the root-only server state.

Finally, open the reported TCP ports (80, 443, 8443, 2053, 2083) in your VPS provider firewall and host firewall as needed. For ongoing user/service administration, SSH into the VPS and run **`sudo menu`** (or `menu` from a root shell).

The steps below are the manual installation path for administrators who want to install or inspect each component separately.

1. **Install prerequisites and Xray-core.** Install `curl`, `unzip`, `ca-certificates`, `git`, and Go 1.24 or newer from the distribution or the official Go downloads. Review and run the official Xray installer, then verify that `/usr/local/bin/xray` exists:

   ```sh
   curl -fsSLo /tmp/install-xray.sh \
     https://github.com/XTLS/Xray-install/raw/main/install-release.sh
   cat /tmp/install-xray.sh
   sudo bash /tmp/install-xray.sh install
   ```

   The project uses the official Xray-core binary and does not modify or vendor it.

2. **Obtain a TLS certificate.** Point DNS to the server and use Certbot's standalone mode (stop any existing web server that holds port 80):

   ```sh
   apt update
   apt install -y certbot
   certbot certonly --standalone -d vpn.example.com
   ```

3. **Build and install this manager and its systemd units.** Clone this repository, then run:

   ```sh
   git clone https://github.com/YoloNet/golang-ssh-vless-autoscript.git
   cd golang-ssh-vless-autoscript
   sudo ./scripts/install.sh
   ```

   The installer builds `vpnctl`, creates an unprivileged `xray` service account, installs the Xray and expiry units, and enables them. It does not initialize the configuration or start Xray yet.

4. **Create Reality credentials and initialize.** Run `xray x25519`; save the printed private key and use its corresponding public key in client configurations. Choose a 1–8 byte hexadecimal short ID (for example `a1b2c3d4`). Copy the certificate to the service-readable directory and initialize using those managed paths:

   ```sh
   sudo install -o root -g xray -m 0640 \
     /etc/letsencrypt/live/vpn.example.com/fullchain.pem /etc/yolonet-vpn/tls.crt
   sudo install -o root -g xray -m 0640 \
     /etc/letsencrypt/live/vpn.example.com/privkey.pem /etc/yolonet-vpn/tls.key
   printf '%s\n' /etc/letsencrypt/live/vpn.example.com | \
     sudo tee /etc/yolonet-vpn/cert-lineage >/dev/null
   sudo chmod 0600 /etc/yolonet-vpn/cert-lineage
   sudo /usr/local/bin/vpnctl init \
     --cert /etc/yolonet-vpn/tls.crt \
     --key /etc/yolonet-vpn/tls.key \
     --reality-dest www.example.org:443 \
     --reality-names www.example.org \
     --reality-private-key 'PRIVATE_KEY_FROM_XRAY_X25519' \
     --reality-short-id a1b2c3d4
   ```

   Use a real TLS-capable destination and a matching Reality server name for your deployment. Keep the Reality private key secret. The installer created `/etc/yolonet-vpn` with permissions that allow the `xray` group to read generated configuration and managed certificates.

5. **Start Xray and enable certificate renewal.** The Xray process runs as the unprivileged `xray` account. Certbot's standalone renewal needs port 80, so the pre/post hooks stop Xray only when it was active before renewal. Install the hooks and start the services:

   ```sh
   sudo install -d -m 0755 \
     /etc/letsencrypt/renewal-hooks/pre \
     /etc/letsencrypt/renewal-hooks/post \
     /etc/letsencrypt/renewal-hooks/deploy
   sudo ln -sf /usr/local/sbin/yolonet-certbot-pre \
     /etc/letsencrypt/renewal-hooks/pre/yolonet-xray
   sudo ln -sf /usr/local/sbin/yolonet-certbot-post \
     /etc/letsencrypt/renewal-hooks/post/yolonet-xray
   sudo ln -sf /usr/local/sbin/yolonet-certbot-renew \
     /etc/letsencrypt/renewal-hooks/deploy/yolonet-xray
   sudo systemctl enable --now xray.service vpnctl-expire.timer
   sudo systemctl status xray.service
   ```

   Certificate renewals are copied into the managed directory by the deploy hook before Xray restarts. `init` refuses to overwrite an existing state file.

## User and service management

Run `sudo menu` for an interactive management screen, or use `vpnctl` commands directly. `vpnctl` writes generated configuration and restarts the Xray systemd service after changes.

```sh
sudo vpnctl add-user --expires 2027-01-31 alice
sudo vpnctl list-users
sudo vpnctl set-expiry alice 2027-03-15
sudo vpnctl set-expiry alice never
sudo vpnctl edit-user alice --new-name alice2
sudo vpnctl edit-user alice2 --reset-credentials
sudo vpnctl delete-user alice2
sudo vpnctl list-services
```

The `add-user` command prints a UUID and password once; deliver credentials to users through a secure channel. VMess and VLESS use the UUID; Trojan uses the password. Resetting credentials disconnects clients until they update their settings. Expiration dates are interpreted as UTC calendar dates and expire after that date. The daily timer runs at 00:05 UTC.

Add a profile on a free port, for example VLESS over HTTPUpgrade with TLS:

```sh
sudo vpnctl add-service --name vless-hu-9443 --port 9443 \
  --protocol vless --network httpupgrade --security tls --path /vpn
```

Other supported values: `--protocol vless|vmess|trojan`, `--network tcp|ws|httpupgrade`, and `--security tls|reality|none`. Add `--flow xtls-rprx-vision` for compatible VLESS+TLS or VLESS+Reality TCP profiles. Reality is restricted to VLESS+TCP and needs the Reality values supplied at `init`. TLS profiles require the configured certificate and key. Non-TLS transport profiles do not protect the connection with TLS; use them only when that is intentional. Xray's current documentation recommends XHTTP over HTTPUpgrade due to HTTPUpgrade's identifiable ALPN behavior.

Remove profiles with `sudo vpnctl remove-service NAME`. `vpnctl render` regenerates `/etc/yolonet-vpn/xray.json` without restarting Xray. Inspect service logs with `sudo journalctl -u xray.service`.

## Security and operations

- Keep `/etc/yolonet-vpn/state.json` and the Reality private key restricted to root. The generated Xray config is readable by the dedicated `xray` service account but not other users.
- Restrict inbound firewall ports to the profiles you actually use. The defaults bind to all interfaces.
- The Certbot deploy hook copies renewed keys into the manager directory with `xray`-readable permissions and restarts Xray.
- Back up the manager directory securely. It contains credentials; keep backups encrypted and root-only.
- This tool does not configure a firewall, DNS, a CDN/reverse proxy, or client applications. It also does not provision TLS certificates.

## Development

```sh
go test ./...
go build ./...
```
