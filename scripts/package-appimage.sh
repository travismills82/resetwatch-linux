#!/usr/bin/env bash
set -euo pipefail

desktop_package=${1:?Desktop payload required}
output=${2:?AppImage output required}
work=${3:?Build work directory required}
app_id=io.github.travismills82.ResetWatch

if [[ $(uname -m) != x86_64 ]]; then
    echo 'AppImage creation requires an x86_64 host.' >&2
    exit 2
fi

download() {
    local checksum=$1 url=$2 file=$3
    curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
        --max-time 120 --retry 2 --output "$file" "$url"
    printf '%s  %s\n' "$checksum" "$file" | sha256sum --check --strict
}

appdir="$work/ResetWatch.AppDir"
docs="$appdir/usr/share/doc/resetwatch"
sources="$docs/appimage-runtime-source"
licenses="$docs/third-party-licenses/appimage-runtime"
tools="$work/appimage-tools"
mkdir -p "$appdir/usr" "$sources" "$licenses" "$tools"
cp -R "$desktop_package/bin" "$desktop_package/share" "$appdir/usr/"
cp -R "$desktop_package/"{third-party-licenses,docs} "$docs/"
install -m 644 "$desktop_package/"{LICENSE,README.md,CHANGELOG.md,CONTRIBUTING.md,SECURITY.md,installation.md,RELEASE_NOTES.md} "$docs/"
install -m 644 packaging/appimage/runtime-source.md "$sources/README.md"
install -m 755 packaging/appimage/AppRun "$appdir/AppRun"
ln -s "usr/share/applications/$app_id.desktop" "$appdir/$app_id.desktop"
ln -s "usr/share/icons/hicolor/256x256/apps/$app_id.png" "$appdir/$app_id.png"
ln -s "$app_id.png" "$appdir/.DirIcon"

commit=dd6cebedcbddde9c82f89b011e8e1d40b6e43868
download ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0 \
    https://github.com/AppImage/appimagetool/releases/download/1.9.1/appimagetool-x86_64.AppImage \
    "$tools/appimagetool.AppImage"
download 2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d \
    https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64 \
    "$tools/runtime-x86_64"
download f5fec23be76e50e2445ed2d018bac49b367490fc483c62c4637e99ec705d27ba \
    "https://codeload.github.com/AppImage/type2-runtime/tar.gz/$commit" \
    "$sources/type2-runtime.tar.gz"
download 70589cfd5e1cff7ccd6ac91c86c01be340b227285c5e200baa284e401eea2ca0 \
    https://github.com/libfuse/libfuse/releases/download/fuse-3.15.0/fuse-3.15.0.tar.xz \
    "$sources/fuse-3.15.0.tar.xz"
download db0238c5981dabbd80ee09ae15387f390091668ca060a7bc38047912491443d3 \
    https://github.com/vasi/squashfuse/archive/0.5.2.tar.gz \
    "$sources/squashfuse-0.5.2.tar.gz"
download a9a118bbe84d8764da0ea0d28b3ab3fae8477fc7e4085d90102b8596fc7c75e4 \
    https://distfiles.alpinelinux.org/distfiles/v3.21/musl-1.2.5.tar.gz \
    "$tools/musl-1.2.5.tar.gz"
download 7055266497633c9025b777c78eb7235af13922117480ed5c674677adc381c9d8 \
    https://raw.githubusercontent.com/facebook/zstd/v1.5.6/LICENSE "$licenses/zstd.txt"
download 845efc77857d485d91fb3e0b884aaa929368c717ae8186b66fe1ed2495753243 \
    https://raw.githubusercontent.com/madler/zlib/v1.3.1/LICENSE "$licenses/zlib.txt"
download 19c99805e7a44a34b297a75d1edea9985e300066dfc024d5c99d4236d4573b5d \
    https://raw.githubusercontent.com/microsoft/mimalloc/v2.1.7/LICENSE "$licenses/mimalloc.txt"
tar -xOf "$sources/type2-runtime.tar.gz" "type2-runtime-$commit/LICENSE" > "$licenses/type2-runtime.txt"
tar -xOf "$sources/fuse-3.15.0.tar.xz" fuse-3.15.0/LGPL2.txt > "$licenses/libfuse.txt"
tar -xOf "$sources/squashfuse-0.5.2.tar.gz" squashfuse-0.5.2/LICENSE > "$licenses/squashfuse.txt"
tar -xOf "$tools/musl-1.2.5.tar.gz" musl-1.2.5/COPYRIGHT > "$licenses/musl.txt"

chmod +x "$tools/appimagetool.AppImage"
ARCH=x86_64 APPIMAGE_EXTRACT_AND_RUN=1 "$tools/appimagetool.AppImage" \
    --runtime-file="$tools/runtime-x86_64" "$appdir" "$output"
