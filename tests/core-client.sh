#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build/module-cache
GOCACHE="$PWD/build/go-cache" go build -o build/test-core ./cmd/taosu-core
xcrun swiftc -module-cache-path "$PWD/build/module-cache" \
	macos/NativeTypes.swift macos/CoreClient.swift macos/CoreService.swift macos/RemoteEngine.swift \
	tests/CoreClient/main.swift -o build/core-client-tests
fixture=$(mktemp -d "$PWD/build/.core-client.XXXXXX")
trap 'rm -rf "$fixture"' EXIT
mkdir -p "$fixture/resources"
printf '你\twq\n好\tvbg\n' > "$fixture/resources/wubi86_jidian.txt"
printf '你\tni\n好\thao\n' > "$fixture/resources/pinyin_simp.txt"
build/core-client-tests "$PWD/build/test-core" "$fixture/resources" "$fixture/user" "$PWD/build/test-external-query"
