#!/bin/sh
set -eu

if [ -f /run/yolonet-certbot-xray-active ]; then
    systemctl start xray.service
    rm -f /run/yolonet-certbot-xray-active
fi
