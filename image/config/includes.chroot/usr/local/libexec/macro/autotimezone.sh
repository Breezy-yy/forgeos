#!/bin/sh
# Set the system timezone automatically from the public IP's geolocation once.
# NetworkManager brings up Ethernet/Wi-Fi; chrony syncs the clock. If the
# lookup fails, the unit retries and the fallback timezone (UTC) stays.
set -u

MARK=/var/lib/macro/timezone-set
[ -f "$MARK" ] && exit 0

TZ=""
if [ -r /etc/macro/timezone ]; then
    TZ="$(tr -d ' \r\n' < /etc/macro/timezone)"
fi

if [ -z "$TZ" ]; then
    TZ="$(curl -fsS --max-time 8 https://ipapi.co/timezone/ 2>/dev/null | tr -d ' \r\n')" || TZ=""
fi
if [ -z "$TZ" ] || ! timedatectl list-timezones 2>/dev/null | grep -Fxq "$TZ"; then
    TZ="$(curl -fsS --max-time 8 'http://ip-api.com/line/?fields=timezone' 2>/dev/null | tr -d ' \r\n')" || TZ=""
fi

if [ -z "$TZ" ] || ! timedatectl list-timezones 2>/dev/null | grep -Fxq "$TZ"; then
    logger -t macro-timezone "could not determine timezone (got '$TZ'); keeping current setting"
    exit 1
fi

timedatectl set-timezone "$TZ"
install -d -m 0755 /var/lib/macro
date -u +%Y-%m-%dT%H:%M:%SZ > "$MARK"
logger -t macro-timezone "timezone set to $TZ"
exit 0
