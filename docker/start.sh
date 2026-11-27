#!/bin/sh
set -eu
umask 077

if [ ! -e /usr/local/bin/rustdesk-api-server-pro ]; then
    ln -s /app/rustdesk-api-server-pro /usr/local/bin/rustdesk-api-server-pro
fi

mkdir -p /app/data
cd /app/data

/app/rustdesk-api-server-pro sync
if [ ! -f .init.lock ] && [ -n "${ADMIN_USER:-}" ] && [ -n "${ADMIN_PASS:-}" ]; then
    /app/rustdesk-api-server-pro user add --admin -- "$ADMIN_USER" "$ADMIN_PASS"
    touch .init.lock
fi

exec /app/rustdesk-api-server-pro start
