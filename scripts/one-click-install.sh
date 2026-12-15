#!/bin/sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
    echo "Run this installer as root: sudo bash one-click-install.sh [domain] [email] [reality-destination] [vpn-username]" >&2
    exit 1
fi

if [ "$#" -gt 4 ]; then
    echo "Usage: one-click-install.sh [domain] [email] [reality-destination] [vpn-username]" >&2
    exit 2
fi

if [ ! -r /etc/os-release ]; then
    echo "Cannot identify this operating system." >&2
    exit 1
fi
. /etc/os-release
case "${ID:-}" in
    ubuntu|debian) ;;
    *)
        echo "This installer supports Ubuntu and Debian only." >&2
        exit 1
        ;;
esac

domain=${1:-}
email=${2:-}
reality_dest=${3:-}
vpn_user=${4:-}
if [ -z "$domain" ]; then
    printf "VPN DNS name (for example vpn.example.com): "
    read -r domain
fi
if [ -z "$email" ]; then
    printf "Email address for Let's Encrypt: "
    read -r email
fi
if [ -z "$reality_dest" ]; then
    printf "Reality target (host:port, hostname, or port; port-only uses test target www.example.org): "
    read -r reality_dest
fi
if [ -z "$vpn_user" ]; then
    printf "Initial VPN username [admin]: "
    read -r vpn_user
    vpn_user=${vpn_user:-admin}
fi
if [ -z "$domain" ] || [ -z "$email" ] || [ -z "$reality_dest" ] || [ -z "$vpn_user" ]; then
    echo "Domain, email, Reality destination, and VPN username are required." >&2
    exit 1
fi
install_dir=/opt/yolonet-vpn
if [ -e "$install_dir" ]; then
    echo "$install_dir already exists; move or remove it before a fresh install." >&2
    exit 1
fi
case "$reality_dest" in
    *:*)
        reality_name=${reality_dest%:*}
        reality_port=${reality_dest##*:}
        ;;
    *[!0-9]*)
        reality_name=$reality_dest
        reality_port=443
        reality_dest=$reality_name:443
        echo "No Reality port supplied; using $reality_dest."
        ;;
    *)
        reality_name=www.example.org
        reality_port=$reality_dest
        reality_dest=$reality_name:$reality_port
        echo "Port-only Reality input; using $reality_dest as a test target. Supply a real host:port for production."
        ;;
esac
case "$reality_port" in
    ''|*[!0-9]*)
        echo "Invalid Reality port; use a numeric port from 1 to 65535." >&2
        exit 1
        ;;
esac
if [ "$reality_port" -lt 1 ] || [ "$reality_port" -gt 65535 ] || [ -z "$reality_name" ]; then
    echo "Invalid Reality destination; use a hostname and port from 1 to 65535." >&2
    exit 1
fi
if [ "$reality_name" = "$domain" ]; then
    echo "Reality target must be an external host, not this VPS's VPN domain." >&2
    exit 1
fi

apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y ca-certificates curl git golang-go certbot iproute2 unzip
if ! go version | awk '{sub(/^go/, "", $3); split($3, v, "."); exit !(v[1] > 1 || (v[1] == 1 && v[2] >= 24))}'; then
    echo "Go 1.24 or newer is required. Install a current Go release, then rerun this installer." >&2
    exit 1
fi

xray_installer=$(mktemp /tmp/yolonet-xray-install.XXXXXX)
trap 'rm -f -- "$xray_installer"' EXIT HUP INT TERM
curl -fsSL https://github.com/XTLS/Xray-install/raw/main/install-release.sh -o "$xray_installer"
bash "$xray_installer" install

git clone --depth 1 https://github.com/YoloNet/golang-ssh-vless-autoscript.git "$install_dir"
"$install_dir/scripts/install.sh"

if ss -H -lnt 'sport = :80' | grep -q .; then
    echo "TCP port 80 is already in use. Stop the service using it before Certbot runs." >&2
    exit 1
fi
certbot certonly --standalone --non-interactive --agree-tos --email "$email" -d "$domain"
install -o root -g xray -m 0640 "/etc/letsencrypt/live/$domain/fullchain.pem" /etc/yolonet-vpn/tls.crt
install -o root -g xray -m 0640 "/etc/letsencrypt/live/$domain/privkey.pem" /etc/yolonet-vpn/tls.key
printf '%s\n' "/etc/letsencrypt/live/$domain" > /etc/yolonet-vpn/cert-lineage
chmod 0600 /etc/yolonet-vpn/cert-lineage

key_output=$(/usr/local/bin/vpnctl reality-keygen)
reality_private_key=$(printf '%s\n' "$key_output" | sed -n 's/^Private key: //p')
reality_public_key=$(printf '%s\n' "$key_output" | sed -n 's/^Public key: //p')
if [ -z "$reality_private_key" ] || [ -z "$reality_public_key" ]; then
    echo "Could not generate Reality key material." >&2
    exit 1
fi
short_id=$(od -An -N4 -tx1 /dev/urandom | tr -d ' \n')
/usr/local/bin/vpnctl init \
    --cert /etc/yolonet-vpn/tls.crt \
    --key /etc/yolonet-vpn/tls.key \
    --reality-dest "$reality_dest" \
    --reality-names "$reality_name" \
    --reality-private-key "$reality_private_key" \
    --reality-short-id "$short_id"
/usr/local/bin/vpnctl add-user "$vpn_user"

install -d -m 0755 \
    /etc/letsencrypt/renewal-hooks/pre \
    /etc/letsencrypt/renewal-hooks/post \
    /etc/letsencrypt/renewal-hooks/deploy
ln -sf /usr/local/sbin/yolonet-certbot-pre /etc/letsencrypt/renewal-hooks/pre/yolonet-xray
ln -sf /usr/local/sbin/yolonet-certbot-post /etc/letsencrypt/renewal-hooks/post/yolonet-xray
ln -sf /usr/local/sbin/yolonet-certbot-renew /etc/letsencrypt/renewal-hooks/deploy/yolonet-xray
systemctl enable --now xray.service vpnctl-expire.timer

printf '\nInstallation complete.\n'
printf 'Open the management menu by running: menu\n'
printf 'Initial VPN account: %s (credentials printed above)\n' "$vpn_user"
printf 'Reality public key for clients: %s\n' "$reality_public_key"
printf 'Reality short ID: %s\n' "$short_id"
printf 'Open TCP ports 80, 443, 8443, 2053, and 2083 in your VPS firewall as needed.\n'
printf 'The Reality private key is stored in the root-only manager state file.\n'
