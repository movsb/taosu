#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
export GOCACHE="$PWD/build/go-cache"
developer=$(xcode-select -p)
if [ ! -d "${DEVELOPER_DIR:-$developer}/Platforms/iPhoneOS.platform" ]; then
	if [ -d /Applications/Xcode.app/Contents/Developer/Platforms/iPhoneOS.platform ]; then
		export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer
	else
		echo '需要完整 Xcode 和 iOS SDK。安装后启动 Xcode 完成首次配置，再重新运行本脚本。' >&2
		exit 1
	fi
fi
mkdir -p build/ios ios/Frameworks
for variant in device simulator-arm64 simulator-amd64; do
	if [ "$variant" = device ]; then
		sdk=iphoneos
		platform=ios16.0
		arch=arm64
	else
		sdk=iphonesimulator
		platform=ios16.0-simulator
		arch="${variant#simulator-}"
	fi
	sdkpath=$(xcrun --sdk "$sdk" --show-sdk-path)
	clang=$(xcrun --sdk "$sdk" --find clang)
	if [ "$arch" = amd64 ]; then clangarch=x86_64; else clangarch=arm64; fi
	mkdir -p "build/ios/$variant"
	GOOS=ios GOARCH="$arch" CGO_ENABLED=1 \
		CC="$clang -target $clangarch-apple-$platform -isysroot $sdkpath" \
		go build -buildmode=c-archive -trimpath -ldflags '-s -w' \
		-o "build/ios/$variant/libTaosuCore.a" ./ios/Bridge
done
mkdir -p build/ios/simulator
xcrun lipo -create build/ios/simulator-arm64/libTaosuCore.a \
	build/ios/simulator-amd64/libTaosuCore.a -output build/ios/simulator/libTaosuCore.a
# Failed builds preserve the last usable framework.
packaging=$(mktemp -d "$PWD/build/ios/package.XXXXXX")
trap 'rm -rf "$packaging"' EXIT
mkdir -p "$packaging/Headers"
cp ios/Bridge/TaosuCore.h "$packaging/Headers/"
xcodebuild -create-xcframework \
	-library "$PWD/build/ios/device/libTaosuCore.a" -headers "$packaging/Headers" \
	-library "$PWD/build/ios/simulator/libTaosuCore.a" -headers "$packaging/Headers" \
	-output "$packaging/TaosuCore.xcframework"
rm -rf ios/Frameworks/TaosuCore.xcframework
mv "$packaging/TaosuCore.xcframework" ios/Frameworks/
python3 scripts/build/build-third-party-notices.py ios/Resources/ThirdPartyNotices.txt
echo '准备完成：用 Xcode 打开 ios/Taosu.xcodeproj，选择 Taosu scheme。'
