#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
shopt -s nullglob

mkdir -p build
tags=()
dicts=(dicts/external/bundle/*.txt)
if [ ${#dicts[@]} -gt 0 ]; then
	tags=(-tags externaldicts)
fi
GOCACHE="$PWD/build/go-cache" go build "${tags[@]}" -o "$1" ./cmd/taosu-query
