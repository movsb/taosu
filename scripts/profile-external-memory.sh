#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
app="${1:-$PWD/build/桃酥.app}"
mkdir -p build
GOCACHE="$PWD/build/go-cache" go build -o build/taosu-profile ./cmd/taosu-profile
build/taosu-profile --resources "$app/Contents/Resources" --query "$app/Contents/MacOS/WubiExternalQuery" --external
