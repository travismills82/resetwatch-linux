#!/usr/bin/env bash
# Verify a local preview without installing it or requiring the private key.
set -euo pipefail
export LC_ALL=C
apk=${1:?usage: scripts/verify-android.sh PREVIEW.apk}
sdk=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-"$HOME/Android/Sdk"}}
tools=${ANDROID_BUILD_TOOLS:-"$sdk/build-tools/36.0.0"}
ndk=${ANDROID_NDK_HOME:-"$sdk/ndk/27.3.13750724"}
if [[ ! -d "$ndk/toolchains" && -z "${ANDROID_NDK_HOME:-}" ]]; then ndk="$sdk/ndk"; fi
elf="$ndk/toolchains/llvm/prebuilt/linux-x86_64/bin/llvm-readelf"
"$tools/apksigner" verify --verbose --print-certs "$apk"
"$tools/zipalign" -c -P 16 4 "$apk"
manifest=$("$tools/aapt" dump badging "$apk")
grep -F "package: name='io.github.travismills82.resetwatch.preview'" <<<"$manifest"
grep -F "sdkVersion:'26'" <<<"$manifest"
grep -F "targetSdkVersion:'37'" <<<"$manifest"
if grep -q '^application-debuggable' <<<"$manifest"; then
    echo 'The preview must be non-debuggable.' >&2
    exit 1
fi
entries=$(unzip -Z1 "$apk")
grep -Fx 'assets/LICENSE.txt' <<<"$entries"
grep -Fx 'assets/GO-LICENSE.txt' <<<"$entries"
for abi in arm64-v8a x86_64; do
    grep -Fxq "lib/$abi/libresetwatch.so" <<<"$entries"
done
work=$(mktemp)
trap 'unlink "$work"' EXIT
while IFS= read -r entry; do
    [[ "$entry" == lib/*.so ]] || continue
    [[ "$entry" =~ ^lib/(arm64-v8a|x86_64)/[a-zA-Z0-9_.-]+\.so$ ]]
    unzip -p "$apk" "$entry" >"$work"
    "$elf" -lW "$work" | awk '
        $1=="LOAD" { seen++; if ($NF != "0x4000" && $NF != "0x10000") bad++ }
        END { if (!seen || bad) { print "Unexpected ELF page alignment"; exit 1 } }'
    printf 'ELF aligned  %s\n' "$entry"
done <<<"$entries"
sha256sum "$apk"
