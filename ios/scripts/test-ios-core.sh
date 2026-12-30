#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
mkdir -p build/ios-smoke build/module-cache
export GOCACHE="$PWD/build/go-cache"
go test ./ios/mobile ./ios/Bridge
CGO_ENABLED=1 go build -buildmode=c-archive -o build/ios-smoke/libTaosuCore.a ./ios/Bridge
xcrun swiftc -module-cache-path "$PWD/build/module-cache" \
	-import-objc-header ios/Bridge/TaosuCore.h \
	ios/SyncSettings.swift ios/Keyboard/MobileEngine.swift ios/tests/IOSCore/main.swift \
	build/ios-smoke/libTaosuCore.a -framework CoreFoundation -lresolv -o build/ios-smoke/test
build/ios-smoke/test
