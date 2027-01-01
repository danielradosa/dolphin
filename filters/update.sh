#!/bin/sh
set -eu

cd "$(dirname "$0")"
list=$(mktemp)
trap 'rm -f "$list"' EXIT
curl -fsSL --retry 3 -o "$list" https://raw.githubusercontent.com/hagezi/dns-blocklists/main/adblock/pro.plus.txt
entries=$(grep -c '^||' "$list")
if [ "$entries" -lt 100000 ]; then
  echo "The new list has only $entries entries, keeping the old one" >&2
  exit 1
fi
gzip -9 -n -c "$list" > pro.plus.txt.gz
echo "$entries entries"
