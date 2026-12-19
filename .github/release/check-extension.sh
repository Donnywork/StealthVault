#!/usr/bin/env bash
# Run from the repository root. GitHub Actions and make extension-ci use the same checks.
set -euo pipefail

version=$(node -p "require('./.release-please-manifest.json')['.']")
revision=$(git rev-parse HEAD)
if [[ "${RELEASE_VERSION:-$version}" != "$version" ]]; then
  echo "Release version does not match the manifest ($version)" >&2
  exit 1
fi
if [[ "${RELEASE_SHA:-$revision}" != "$revision" ]]; then
  echo "Release SHA does not match the checkout ($revision)" >&2
  exit 1
fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

case "${1:-}" in
  package)
    cd walletchan
    archive="apps/extension/zip/StealthVault-Wallet-Chrome-Extension-$version.zip"
    SVAULT_VERSION="$version" pnpm zip
    unzip -p "$archive" SOURCE_CODE.txt | grep -Fx "Corresponding source: https://github.com/Donnywork/StealthVault/tree/$revision/walletchan"
    shasum -a 256 "$archive" > "$work/wallet.sha256"
    SVAULT_VERSION="$version" pnpm zip
    shasum -a 256 -c "$work/wallet.sha256"
    if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
      echo "version=$version" >> "$GITHUB_OUTPUT"
    fi
    ;;
  pairing)
    make -C vault release-nogui VERSION=pairing-test OUT_DIR="$work/pairing"
    binary="$work/pairing/$(go env GOOS)-$(go env GOARCH)/svault-nogui"
    releases=https://github.com/Donnywork/StealthVault/releases/download
    mkdir "$work/prior"
    for pair in 0.1.0:4.4.0 0.1.1:0.1.1; do
      file="StealthVault-Wallet-Chrome-Extension-${pair#*:}.zip"
      curl -fsSL --retry 3 "$releases/vault-v${pair%:*}/$file" -o "$work/prior/$file"
    done
    cd walletchan/apps/extension
    node scripts/stealthvault-pairing-smoke.mjs "$binary" "$version" "$work/prior"
    ;;
  *)
    echo "Usage: $0 package|pairing" >&2
    exit 2
    ;;
esac
