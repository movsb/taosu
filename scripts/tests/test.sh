#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
bash scripts/tests/dictionary-conversion.sh
mkdir -p build/module-cache
GOCACHE="$PWD/build/go-cache" go test ./...
GOCACHE="$PWD/build/go-cache" go build -tags testdicts -o build/test-taosu-query ./cmd/taosu-query
xcrun swiftc -module-cache-path "$PWD/build/module-cache" \
	macos/NativeTypes.swift macos/CoreClient.swift macos/CoreService.swift macos/RemoteEngine.swift macos/KeyEvent.swift macos/ProcessLifecycle.swift \
	macos/tests/KeyEventTests.swift macos/tests/ProcessLifecycleTests.swift macos/tests/main.swift -o build/tests
./build/tests

bash macos/tests/core-client.sh

bash windows/tests/core-cpp-client.sh
