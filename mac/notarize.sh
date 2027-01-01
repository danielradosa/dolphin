#!/bin/bash
set -euo pipefail

archive="$1"
key="$RUNNER_TEMP/notary.p8"
result="$RUNNER_TEMP/notary.json"
trap 'rm -f "$key"' EXIT
printf '%s\n' "$NOTARY_KEY" > "$key"
credentials=(--key "$key" --key-id "$NOTARY_KEY_ID" --issuer "$NOTARY_ISSUER")

xcrun notarytool submit "$archive" "${credentials[@]}" --wait --timeout 45m --output-format json > "$result" || true
cat "$result"
if [ "$(plutil -extract status raw "$result")" != Accepted ]; then
  xcrun notarytool log "$(plutil -extract id raw "$result")" "${credentials[@]}"
  exit 1
fi
xcrun stapler staple "$archive"
spctl --assess --type open --context context:primary-signature --verbose=2 "$archive"
