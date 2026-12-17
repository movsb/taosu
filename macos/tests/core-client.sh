#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
mkdir -p build/module-cache
GOCACHE="$PWD/build/go-cache" go build -tags testdicts -o build/test-core ./cmd/taosu-core
xcrun swiftc -module-cache-path "$PWD/build/module-cache" \
	macos/NativeTypes.swift macos/CoreClient.swift macos/CoreService.swift macos/RemoteEngine.swift \
	macos/tests/CoreClient/main.swift -o build/core-client-tests
fixture=$(mktemp -d "$PWD/build/.core-client.XXXXXX")
trap 'rm -rf "$fixture"' EXIT
mkdir -p "$fixture/resources" "$fixture/user"
printf '你\twq\n好\tvbg\n' > "$fixture/user/wubi.txt"
printf '你\tni\n好\thao\n' > "$fixture/user/pinyin.txt"
build/core-client-tests "$PWD/build/test-core" "$fixture/resources" "$fixture/user" "$PWD/build/test-taosu-query"
