#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
mkdir -p build/core-client-objects
flags=(-std=c++17 -O2 -Wall -Wextra -Wpedantic -Iwindows/src -isystem "$(xcrun --show-sdk-path)/usr/include/c++/v1")
objects=()
for name in core_client remote_session text json file_io key_tracker; do
	object="$PWD/build/core-client-objects/$name.o"
	xcrun clang++ "${flags[@]}" -c "windows/src/$name.cpp" -o "$object"
	objects+=("$object")
done
xcrun clang++ "${flags[@]}" windows/tests/core_client_test.cpp "${objects[@]}" -o build/core-cpp-client-tests
xcrun clang++ "${flags[@]}" windows/tools/core_cli.cpp "${objects[@]}" -o build/core-cpp-cli
xcrun clang++ "${flags[@]}" windows/tests/host_test.cpp "${objects[@]}" -o build/core-cpp-host-tests
build/core-cpp-host-tests
python3 windows/tests/core-client.py --client build/core-cpp-client-tests --core build/test-core --query build/test-taosu-query --cli build/core-cpp-cli
