#!/usr/bin/env bash
# Run Android-specific integration tests on one explicitly selected emulator.
# Do not use connectedAndroidTest, which deploys to every attached phone.
set -euo pipefail
cd "$(dirname "$0")/.."
serial=${1:?usage: scripts/test-android.sh emulator-PORT}
[[ "$serial" =~ ^emulator-[0-9]+$ ]] || { echo "Select a test emulator." >&2; exit 1; }
export ANDROID_HOME=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-"$HOME/Android/Sdk"}}
adb=("$ANDROID_HOME/platform-tools/adb" -s "$serial")
[[ "$("${adb[@]}" shell getprop ro.kernel.qemu | tr -d '\r')" == 1 ]]
[[ "$("${adb[@]}" shell getprop sys.boot_completed | tr -d '\r')" == 1 ]]
abi=$("${adb[@]}" shell getprop ro.product.cpu.abi | tr -d '\r')
case "$abi" in
  arm64-v8a) arch=arm64; target=aarch64-linux-android ;;
  x86_64) arch=amd64; target=x86_64-linux-android ;;
  *) echo 'Unsupported emulator ABI' >&2; exit 1 ;;
esac
ndk=${ANDROID_NDK_HOME:-"$ANDROID_HOME/ndk/27.3.13750724"}
if [[ ! -d "$ndk/toolchains" && -z "${ANDROID_NDK_HOME:-}" ]]; then ndk="$ANDROID_HOME/ndk"; fi
mkdir -p dist/validation
testbin=dist/validation/monitor-"$abi".test
CGO_ENABLED=1 GOOS=android GOARCH="$arch" CC="$ndk/toolchains/llvm/prebuilt/linux-x86_64/bin/${target}26-clang" \
    go test -c -ldflags="-s -w -extldflags=-Wl,-z,max-page-size=16384,-z,common-page-size=16384" -o "$testbin" .
remote="/data/local/tmp/resetwatch-tests-$$"
trap '"${adb[@]}" shell rm -f "$remote"' EXIT
"${adb[@]}" push "$testbin" "$remote"
"${adb[@]}" shell "chmod 700 $remote && TMPDIR=/data/local/tmp $remote -test.run '^TestHandset' -test.count=3 -test.v"
(cd android && ./gradlew :app:assembleDebug :app:assembleDebugAndroidTest)
"${adb[@]}" install -r android/app/build/outputs/apk/debug/app-debug.apk
"${adb[@]}" install -r android/app/build/outputs/apk/androidTest/debug/app-debug-androidTest.apk
if [[ $("${adb[@]}" shell getprop ro.build.version.sdk | tr -d '\r') -ge 33 ]]; then
    "${adb[@]}" shell pm grant io.github.travismills82.resetwatch.debug android.permission.POST_NOTIFICATIONS
fi
"${adb[@]}" shell am instrument -w io.github.travismills82.resetwatch.debug.test/androidx.test.runner.AndroidJUnitRunner \
    | tr -d '\r' | tee dist/validation/instrumentation.txt
grep -Eq '^OK \([1-9][0-9]* tests?\)$' dist/validation/instrumentation.txt
