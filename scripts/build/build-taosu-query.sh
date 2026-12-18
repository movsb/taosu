#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
mkdir -p build
GOCACHE="$PWD/build/go-cache" go build -trimpath -ldflags '-s -w' -o "$1" ./cmd/taosu-query
