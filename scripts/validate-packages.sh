#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

tag=${1:?Usage: scripts/validate-packages.sh VERSION DIRECTORY TARGET...}
dist=$(realpath -- "${2:?Package directory required}")
shift 2
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
declare -A selected=()
for target do
    case $target in
        linux-amd64|linux-arm64|windows-amd64|deb|appimage|headless) selected[$target]=1 ;;
        *) printf 'Unknown target %s\n' "$target" >&2; exit 2 ;;
    esac
done

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
app_id=io.github.travismills82.ResetWatch
base=ResetWatch-$tag
desktop="share/applications/$app_id.desktop"
icon="share/icons/hicolor/256x256/apps/$app_id.png"
autostart="share/resetwatch/resetwatch-autostart.desktop"

checksum_files=()
check_payload() {
    local root=$1 arch=$2 headless=$3
    local binary="$root/bin/resetwatch" machine header program_headers
    test -x "$binary"
    if [[ $arch == amd64 ]]; then machine='Advanced Micro Devices X86-64'; else machine=AArch64; fi
    header=$(readelf -h "$binary")
    [[ $header == *"$machine"* ]]
    if [[ $headless == yes ]]; then
        program_headers=$(readelf -l "$binary")
        [[ $program_headers != *INTERP* ]]
    fi
    if [[ $arch == amd64 && $(uname -m) == x86_64 ]] ||
       [[ $arch == arm64 && $(uname -m) == aarch64 ]]; then
        local output
        output=$("$binary" --version)
        [[ $output == *"${tag#v}"* ]]
    fi
}
check_desktop() {
    local root=$1
    test -f "$root/$icon"
    test -f "$root/share/metainfo/$app_id.appdata.xml"
    [[ $(file -b "$root/$icon") == PNG\ image\ data,* ]]
    desktop-file-validate "$root/$desktop" "$root/$autostart"
}
check_docs() {
    local root=$1
    for doc in LICENSE README.md CHANGELOG.md installation.md RELEASE_NOTES.md; do
        test -s "$root/$doc"
    done
    test -s "$root/third-party-licenses/go/LICENSE"
    test -s "$root/docs/linux-dashboard.png"
    test -s "$root/docs/android-dashboard.png"
    test -s "$root/docs/windows-dashboard.png"
}

for arch in amd64 arm64; do
    [[ ${selected[linux-$arch]+yes} ]] || continue
    name="$base-linux-$arch"
    root="$work/$name"
    checksum_files+=("$name.tar.gz")
    tar -C "$work" -xzf "$dist/$name.tar.gz"
    check_payload "$root" "$arch" no
    check_desktop "$root"
    check_docs "$root"
    test -f "$root/share/systemd/user/resetwatch.service"

    if [[ ${selected[deb]+yes} ]]; then
        filename="$name.deb"
        checksum_files+=("$filename")
        [[ $(dpkg-deb -f "$dist/$filename" Version) == "${tag#v}" ]]
        [[ $(dpkg-deb -f "$dist/$filename" Architecture) == "$arch" ]]
        [[ $(dpkg-deb -f "$dist/$filename" Depends) == *libgtk-4-1* ]]
        extracted="$work/deb-$arch"
        dpkg-deb -R "$dist/$filename" "$extracted"
        (cd "$extracted" && md5sum --check --strict --quiet DEBIAN/md5sums)
        check_payload "$extracted/usr" "$arch" no
        check_desktop "$extracted/usr"
        check_docs "$extracted/usr/share/doc/resetwatch"
        cmp "$root/bin/resetwatch" "$extracted/usr/bin/resetwatch"
        cmp "$root/share/systemd/user/resetwatch.service" "$extracted/usr/lib/systemd/user/resetwatch.service"
    fi

    if [[ ${selected[headless]+yes} ]]; then
        name="$base-headless-linux-$arch"
        checksum_files+=("$name.tar.gz")
        tar -C "$work" -xzf "$dist/$name.tar.gz"
        check_payload "$work/$name" "$arch" yes
        check_docs "$work/$name"
        test -f "$work/$name/share/systemd/user/resetwatch.service"
        test ! -d "$work/$name/share/applications"
    fi
done

if [[ ${selected[appimage]+yes} ]]; then
    filename="$base-linux-x86_64.AppImage"
    checksum_files+=("$filename")
    # GitHub's artifact download does not preserve executable bits for loose files.
    install -m 755 "$dist/$filename" "$work/$filename"
    if [[ $(uname -m) == x86_64 ]]; then
        (cd "$work" && "./$filename" --appimage-extract > /dev/null)
        appdir="$work/squashfs-root"
        cmp "$appdir/usr/bin/resetwatch" "$work/$base-linux-amd64/bin/resetwatch"
        check_desktop "$appdir/usr"
        check_docs "$appdir/usr/share/doc/resetwatch"
        test -f "$appdir/usr/share/doc/resetwatch/appimage-runtime-source/fuse-3.15.0.tar.xz"
        output=$("$appdir/AppRun" --version)
        [[ $output == *"${tag#v}"* ]]
    fi
fi

if [[ ${selected[windows-amd64]+yes} ]]; then
    filename="$base-win-x64.zip"
    checksum_files+=("$filename")
    unzip -tq "$dist/$filename"
    unzip -q "$dist/$filename" -d "$work/windows"
    check_docs "$work/windows"
    build_info=$(go version -m "$work/windows/ResetWatch.exe")
    [[ $build_info == *GOOS=windows* && $build_info == *GOARCH=amd64* ]]
    strings -a "$work/windows/ResetWatch.exe" | grep -Fx -- "${tag#v}" > /dev/null
    windows_info=$(objdump -p "$work/windows/ResetWatch.exe")
    [[ $windows_info == *'Windows GUI'* ]]
fi

(
    cd "$dist"
    sha256sum --check --strict SHA256SUMS
    expected=$(sha256sum -- "${checksum_files[@]}" | sort)
    actual=$(sort SHA256SUMS)
    [[ $actual == "$expected" ]]
)
printf 'Package structure, binaries, and checksums passed.\n'
