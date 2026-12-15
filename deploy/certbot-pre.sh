#!/bin/sh
set -eu

if systemctl is-active --quiet xray.service; then
    touch /run/yolonet-certbot-xray-active
    systemctl stop xray.service
fi
