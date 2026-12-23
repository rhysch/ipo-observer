#!/usr/bin/env bash
set -eu
set +x
umask 077
dir="${XDG_CONFIG_HOME:-$HOME/.config}/ipo-observer"
mkdir -p "$dir"
if [[ -e "$dir/openrouter" ]]; then
 read -rp "Replace the existing local owner key? [y/N] " confirm
 [[ "$confirm" == y ]] || exit 0
fi
read -rsp "Owner OpenRouter key (hidden): " value
printf '\n'
if [[ "$value" != sk-or-?* || "$value" =~ [[:space:]] ]]; then
 echo "Expected the full OpenRouter key." >&2
 exit 1
fi
tmp=$(mktemp "$dir/key.XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
printf '%s' "$value" > "$tmp"
mv "$tmp" "$dir/openrouter"
echo "Saved to your private user configuration. Run bash start.sh when ready."
