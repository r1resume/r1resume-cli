#!/usr/bin/env bash
set -euo pipefail

binary=${1:?Pass the r1r binary path}
: "${MACOS_SIGN_P12:?Set MACOS_SIGN_P12}"
: "${MACOS_SIGN_PASSWORD:?Set MACOS_SIGN_PASSWORD}"
: "${MACOS_NOTARY_KEY:?Set MACOS_NOTARY_KEY}"
: "${MACOS_NOTARY_KEY_ID:?Set MACOS_NOTARY_KEY_ID}"
: "${MACOS_NOTARY_ISSUER_ID:?Set MACOS_NOTARY_ISSUER_ID}"

umask 077
workdir=$(mktemp -d)
keychain="$workdir/release.keychain-db"
cleanup() {
  security delete-keychain "$keychain" >/dev/null 2>&1 || true
  rm -rf "$workdir"
}
trap cleanup EXIT

printf '%s' "$MACOS_SIGN_P12" | base64 --decode > "$workdir/developer-id.p12"
printf '%s' "$MACOS_NOTARY_KEY" | base64 --decode > "$workdir/notary-key.p8"

keychain_password=$(openssl rand -hex 32)
security create-keychain -p "$keychain_password" "$keychain"
security unlock-keychain -p "$keychain_password" "$keychain"
security import "$workdir/developer-id.p12" -k "$keychain" -f pkcs12 \
  -P "$MACOS_SIGN_PASSWORD" -T /usr/bin/codesign
security set-key-partition-list -S apple-tool:,apple: -s -k "$keychain_password" "$keychain"
keychain_search_list=$(security list-keychains -d user)
printf '"%s"\n%s\n' "$keychain" "$keychain_search_list" | xargs security list-keychains -d user -s

codesign --force --sign "Developer ID Application" --keychain "$keychain" \
  --options runtime --timestamp "$binary"
codesign --verify --strict --verbose \
  -R='anchor apple generic and certificate leaf[field.1.2.840.113635.100.6.1.13] exists' "$binary"

ditto -c -k --norsrc "$binary" "$workdir/r1r.zip"
xcrun notarytool submit "$workdir/r1r.zip" --wait --timeout 20m --output-format json \
  --key "$workdir/notary-key.p8" --key-id "$MACOS_NOTARY_KEY_ID" \
  --issuer "$MACOS_NOTARY_ISSUER_ID" | tee "$workdir/notary.json"

status=$(plutil -extract status raw -o - "$workdir/notary.json")
if [[ "$status" != Accepted ]]; then
  printf 'Notarization was not accepted: %s\n' "$status" >&2
  exit 1
fi
