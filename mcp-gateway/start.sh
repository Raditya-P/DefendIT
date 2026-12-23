#!/bin/sh
set -eu
umask 077
node /opt/gateway/configure.mjs > /tmp/servers.json
exec env -i HOME=/tmp PATH="$PATH" node /opt/gateway/node_modules/.bin/supergateway --config /tmp/servers.json
