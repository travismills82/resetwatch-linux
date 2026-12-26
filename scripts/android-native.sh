#!/usr/bin/env bash
# Build the existing Go monitor as a JNI library for the two supported ABIs.
set -euo pipefail
cd "$(dirname "$0")/.."
dest=${1:?usage: scripts/android-native.sh OUTPUT_DIRECTORY VERSION}
version=${2:?missing app version}
[[ "$version" =~ ^[0-9a-zA-Z.-]+$ ]]
sdk=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-"$HOME/Android/Sdk"}}
ndk=${ANDROID_NDK_HOME:-"$sdk/ndk/27.3.13750724"}
if [[ ! -d "$ndk/toolchains" && -z "${ANDROID_NDK_HOME:-}" ]]; then ndk="$sdk/ndk"; fi
toolchain="$ndk/toolchains/llvm/prebuilt/linux-x86_64/bin"
if [[ ! -x "$toolchain/llvm-readelf" ]]; then
    echo 'Set ANDROID_NDK_HOME to your Linux Android NDK directory (r27d or newer).' >&2
    exit 1
fi
mkdir -p "$dest/assets"
cp LICENSE "$dest/assets/LICENSE.txt"
cp "$(go env GOROOT)/LICENSE" "$dest/assets/GO-LICENSE.txt"
build_abi() {
    local abi="$1" arch="$2" target="$3"
    local lib="$dest/jniLibs/$abi/libresetwatch.so"
    mkdir -p "$(dirname "$lib")"
    echo "Building $abi"
    CGO_ENABLED=1 GOOS=android GOARCH="$arch" CC="$toolchain/${target}26-clang" \
        go build -trimpath -buildvcs=false -buildmode=c-shared \
        -ldflags="-s -w -X main.version=$version -extldflags=-Wl,-z,max-page-size=16384,-z,common-page-size=16384,-soname,libresetwatch.so" \
        -o "$lib" .
    rm -f "${lib%.so}.h"
    "$toolchain/llvm-readelf" -lW "$lib" | awk '
        $1=="LOAD" { seen++; if ($NF != "0x4000" && $NF != "0x10000") bad++ }
        END { if (!seen || bad) { print "Unexpected ELF page alignment"; exit 1 } }'
}
build_abi arm64-v8a arm64 aarch64-linux-android
build_abi x86_64 amd64 x86_64-linux-android
