#!/bin/sh
set -eu

dir=${OUT_DIR:-}
if [ -z "$dir" ] && [ -t 0 ]; then
    printf 'Current directory: %s\n' "$PWD"
    printf 'Build directory (relative or absolute, Enter for current directory): '
    IFS= read -r dir
fi

case "$dir" in
    "") dir=. ;;
    '~') dir=$HOME ;;
    '~/'*) dir=$HOME/${dir#\~/} ;;
esac

mkdir -p -- "$dir"
dir=$(CDPATH= cd -P -- "$dir" && pwd -P)
wallet_id=$(python3 scripts/local_wallet_id.py)
if [ "$(go env GOOS)" = windows ]; then
    python3 scripts/build_windows.py "$dir/svault.exe" "$wallet_id"
else
    go build -ldflags="${1:-} -X github.com/Donnywork/localvault/internal/chromereg.buildExtensionID=$wallet_id" -tags production,gtk3 -o "$dir/svault" .
fi
go build -ldflags="${1:-}" -o "$dir/" ./cmd/lvtool
printf 'Built svault and lvtool in %s\n' "$dir"
