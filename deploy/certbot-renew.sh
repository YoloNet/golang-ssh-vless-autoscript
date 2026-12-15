#!/bin/sh
set -eu

: "${RENEWED_LINEAGE:?Run this hook through certbot's deploy hook environment}"
IFS= read -r configured_lineage < /etc/yolonet-vpn/cert-lineage
if [ "$RENEWED_LINEAGE" != "$configured_lineage" ]; then
    exit 0
fi

install -o root -g xray -m 0640 "$RENEWED_LINEAGE/fullchain.pem" /etc/yolonet-vpn/tls.crt
install -o root -g xray -m 0640 "$RENEWED_LINEAGE/privkey.pem" /etc/yolonet-vpn/tls.key
systemctl try-restart xray.service
