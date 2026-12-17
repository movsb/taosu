#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
bash tests/dictionary-conversion.sh
mkdir -p build/module-cache
GOCACHE="$PWD/build/go-cache" go test ./...
GOCACHE="$PWD/build/go-cache" go build -tags testdicts -o build/test-taosu-query ./cmd/taosu-query
xcrun swiftc -module-cache-path "$PWD/build/module-cache" \
	macos/NativeTypes.swift macos/CoreClient.swift macos/CoreService.swift macos/RemoteEngine.swift macos/KeyEvent.swift macos/ProcessLifecycle.swift \
	tests/KeyEventTests.swift tests/ProcessLifecycleTests.swift tests/main.swift -o build/tests
./build/tests

bash tests/core-client.sh

bash tests/core-cpp-client.sh
