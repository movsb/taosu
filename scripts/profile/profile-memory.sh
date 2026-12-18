#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
mkdir -p build
GOCACHE="$PWD/build/go-cache" go build -o build/taosu-profile ./cmd/taosu-profile
build/taosu-profile --resources "$PWD"
