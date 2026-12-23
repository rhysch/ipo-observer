#!/bin/sh
set -eu
cd "$(dirname "$0")"
keyfile="${XDG_CONFIG_HOME:-$HOME/.config}/ipo-observer/openrouter"
if [ -z "${OPENROUTER_API_KEY:-}" ] && [ -r "$keyfile" ]; then
 OPENROUTER_API_KEY=$(cat "$keyfile")
 export OPENROUTER_API_KEY
fi
if [ -x ./ipo-observer ]; then
 exec ./ipo-observer -open "$@"
fi
export GOCACHE="$PWD/.go-cache"
exec go run -buildvcs=false -p 1 . -open "$@"
