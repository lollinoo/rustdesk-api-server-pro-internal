#!/bin/sh
umask 077

if [ ! -f /usr/local/bin/rustdesk-api-server-pro ]; then
    ln -s /app/rustdesk-api-server-pro /usr/local/bin/rustdesk-api-server-pro
fi

mkdir -p /app/data || exit $?

cd /app/data || exit $?

/app/rustdesk-api-server-pro sync || exit $?

if [ ! -f /app/data/.init.lock ] && [ -n "$ADMIN_USER" ] && [ -n "$ADMIN_PASS" ]; then
    /app/rustdesk-api-server-pro user add $ADMIN_USER $ADMIN_PASS --admin
    touch /app/data/.init.lock
fi

/app/rustdesk-api-server-pro start
