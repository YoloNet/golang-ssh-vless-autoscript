#!/bin/sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
    echo "Run this installer as root (for example: sudo ./scripts/install.sh)" >&2
    exit 1
fi

if ! command -v go >/dev/null 2>&1; then
    echo "Go is required; install Go 1.24 or newer before running this script." >&2
    exit 1
fi
if [ ! -x /usr/local/bin/xray ]; then
    echo "Install the official Xray binary at /usr/local/bin/xray before running this script." >&2
    exit 1
fi

repo_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
if ! getent group xray >/dev/null 2>&1; then
    groupadd --system xray
fi
if ! id xray >/dev/null 2>&1; then
    useradd --system --gid xray --home-dir /nonexistent --shell /usr/sbin/nologin xray
fi

cd "$repo_dir"
go build -trimpath -ldflags="-s -w" -o /usr/local/bin/vpnctl ./cmd/vpnctl
chmod 0755 /usr/local/bin/vpnctl
install -d -o root -g xray -m 2750 /etc/yolonet-vpn
install -o root -g root -m 0644 deploy/xray.service /etc/systemd/system/xray.service
install -o root -g root -m 0644 deploy/vpnctl-expire.service /etc/systemd/system/vpnctl-expire.service
install -o root -g root -m 0644 deploy/vpnctl-expire.timer /etc/systemd/system/vpnctl-expire.timer
install -o root -g root -m 0755 deploy/certbot-renew.sh /usr/local/sbin/yolonet-certbot-renew
install -o root -g root -m 0755 deploy/certbot-pre.sh /usr/local/sbin/yolonet-certbot-pre
install -o root -g root -m 0755 deploy/certbot-post.sh /usr/local/sbin/yolonet-certbot-post
install -o root -g root -m 0755 deploy/menu.sh /usr/local/bin/menu
systemctl daemon-reload
systemctl stop xray.service
systemctl enable xray.service vpnctl-expire.timer

echo "vpnctl installed. Initialize it before starting Xray; see README.md."
