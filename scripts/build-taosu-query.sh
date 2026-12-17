#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
shopt -s nullglob

mkdir -p build
staging=$(mktemp -d "$PWD/build/.taosu-query.XXXXXX")
trap 'rm -rf "$staging"' EXIT
cp cmd/taosu-query/main.go "$staging/"
mkdir -p "$staging/dictionaries/external/bundle"
cp cmd/taosu-query/dictionaries/README.md "$staging/dictionaries/"
dicts=(dicts/external/bundle/*.txt)
if [ ${#dicts[@]} -gt 0 ]; then
	cp "${dicts[@]}" "$staging/dictionaries/external/bundle/"
fi
GOCACHE="$PWD/build/go-cache" go build -o "$1" "$staging"
