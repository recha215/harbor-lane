#!/bin/sh
# Starts the three neutral-named components:
#   core    = Mihomo (userspace OpenVPN outbound, VLESS+WS listeners)
#   edge    = Caddy (path router + subscription feed + cover page)
#   refresh = periodic pool refresher with hot-reload
# Secrets come from env: APP_UUID, FEED_TOKEN, APP_DOMAIN (for the feed).
mkdir -p /tmp/lists /tmp/feed
[ -f /etc/app/feed/list.txt ] && cp /etc/app/feed/list.txt /tmp/feed/list.txt
for f in /etc/app/seeds/*.yaml; do
  b=$(basename "$f")
  [ -f "/tmp/lists/$b" ] || cp "$f" "/tmp/lists/$b"
done
sed "s/__APP_UUID__/${APP_UUID}/g" /etc/app/core.yaml > /tmp/core.yaml
sed "s/__FEED_TOKEN__/${FEED_TOKEN}/g; s/__PORT_LINE__/:${PORT:-8080}/" /etc/app/edge.conf > /tmp/edge.conf
/usr/local/bin/core -d /tmp -f /tmp/core.yaml &
/usr/local/bin/refresh &
exec /usr/local/bin/edge run --config /tmp/edge.conf --adapter caddyfile
