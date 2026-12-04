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
if [ "$(go env GOOS)" = windows ]; then
    python3 scripts/build_windows.py "$dir/svault.exe"
else
    go build "$@" -tags production,gtk3 -o "$dir/svault" .
fi
go build "$@" -o "$dir/" ./cmd/lvtool
printf 'Built svault and lvtool in %s\n' "$dir"
