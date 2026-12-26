#!/usr/bin/env bash
# Produce a locally signed, non-debuggable, side-by-side install. Never publish
# this as a production update. Its identity stays private to this workstation.
set -euo pipefail
cd "$(dirname "$0")/.."
export ANDROID_HOME=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-"$HOME/Android/Sdk"}}
tools=${ANDROID_BUILD_TOOLS:-"$ANDROID_HOME/build-tools/36.0.0"}
signing="${XDG_DATA_HOME:-$HOME/.local/share}/resetwatch-android/signing"
case "$(realpath -m "$signing")/" in
    "$PWD/"*) echo 'The signing directory must be outside the repository.' >&2; exit 1;;
esac
[[ -x "$tools/apksigner" && -x "$tools/zipalign" ]] || { echo 'Set ANDROID_BUILD_TOOLS to your Android build-tools directory.' >&2; exit 1; }
(cd android && ./gradlew :app:assemblePreview)
input=android/app/build/outputs/apk/preview/app-preview-unsigned.apk
"$tools/zipalign" -c -P 16 4 "$input"
umask 077
mkdir -p "$signing"
if [[ -L "$signing" || ! -O "$signing" || "$(stat -c %a "$signing")" != 700 ]]; then
    echo 'Expected a private 0700 signing directory.' >&2
    exit 1
fi
exec 9>"$signing/lock"
flock 9
key="$signing/preview.p12"
pass="$signing/preview.pass"
if [[ ! -e "$key" && ! -e "$pass" ]]; then
    openssl rand -hex 32 > "$pass"
    keytool -genkeypair -storetype PKCS12 -keystore "$key" -storepass:file "$pass" \
        -alias resetwatch-preview -dname "CN=ResetWatch local preview" \
        -keyalg RSA -keysize 3072 -validity 10000
fi
for file in "$key" "$pass"; do
    if [[ ! -s "$file" || -L "$file" || ! -O "$file" || "$(stat -c %a "$file")" != 600 ]]; then
        echo 'Missing or unsafe preview signing files. Restore the original files to preserve updates.' >&2
        exit 1
    fi
done
out=dist/android
mkdir -p "$out"
version=$("$tools/aapt" dump badging "$input" | sed -n "s/^package: .*versionName='\([^']*\)'.*/\1/p")
[[ "$version" =~ ^[0-9a-zA-Z.-]+$ ]]
apk="ResetWatch-v$version-preview.apk"
"$tools/apksigner" sign --ks "$key" --ks-pass "file:$pass" --ks-key-alias resetwatch-preview \
    --v4-signing-enabled false --out "$out/$apk" "$input"
scripts/verify-android.sh "$out/$apk"
(cd "$out" && sha256sum "$apk" > SHA256SUMS && sha256sum -c SHA256SUMS)
echo "$out/$apk"
