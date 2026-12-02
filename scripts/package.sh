#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C GOAMD64=v1 GOARM64=v8.0
cd "$(dirname -- "${BASH_SOURCE[0]}")/.."

usage() {
    cat <<'HELP'
Usage: scripts/package.sh vMAJOR.MINOR.PATCH TARGET [TARGET ...]
Targets: linux-amd64 linux-arm64 windows-amd64 deb appimage headless
Linux targets always create desktop tarballs. deb and headless apply to each
selected Linux architecture. appimage requires linux-amd64.
Set RESETWATCH_DIST_DIR to override dist/<version> (output must be new).
HELP
}
if [[ ${1:-} == --help ]]; then
    usage
    exit
fi
if (( $# < 2 )) || [[ ! $1 =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
    usage >&2
    exit 2
fi
tag=$1
shift
declare -A selected=()
for target do
    case $target in
        linux-amd64|linux-arm64|windows-amd64|deb|appimage|headless) selected[$target]=1 ;;
        *) printf 'Unknown target %s\n' "$target" >&2; exit 2 ;;
    esac
done
if [[ ! ${selected[linux-amd64]+yes}${selected[linux-arm64]+yes} ]] &&
   [[ ${selected[deb]+yes}${selected[appimage]+yes}${selected[headless]+yes} || ! ${selected[windows-amd64]+yes} ]]; then
    echo 'Select a Linux architecture for Linux packages.' >&2
    exit 2
fi
if [[ ${selected[appimage]+yes} && ! ${selected[linux-amd64]+yes} ]]; then
    echo 'The x86_64 AppImage requires linux-amd64.' >&2
    exit 2
fi

output=$(realpath -m -- "${RESETWATCH_DIST_DIR:-dist/$tag}")
if [[ -e $output ]]; then
    printf 'Output already exists: %s\n' "$output" >&2
    exit 2
fi
mkdir -p -- "$(dirname -- "$output")"
work=$(mktemp -d "$(dirname -- "$output")/.resetwatch-package.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
out=$work/output
mkdir -p -- "$out"
export SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct)}
app_id=io.github.travismills82.ResetWatch
version="${tag#v}"
base="ResetWatch-$tag"
ldflags="-s -w -X main.version=$version"

# Include the licenses of all modules in the build list and the toolchain.
go mod download
go list -m -f '{{if not .Main}}{{.Path}}{{"\t"}}{{.Dir}}{{end}}' all > "$work/modules"
mkdir -p "$work/licenses/go"
install -m 644 "$(go env GOROOT)/LICENSE" "$work/licenses/go/LICENSE"
while IFS=$'\t' read -r module dir; do
    [[ -n $module ]] || continue
    if [[ -z $dir ]]; then
        go mod download "$module"
        dir=$(go list -m -f '{{.Dir}}' "$module")
    fi
    shopt -s nullglob
    notices=("$dir"/LICENSE* "$dir"/COPYING* "$dir"/NOTICE* "$dir"/PATENTS*)
    shopt -u nullglob
    if (( ${#notices[@]} == 0 )); then
        printf 'Review licensing for module %s\n' "$module" >&2
        exit 1
    fi
    mkdir -p -- "$work/licenses/$module"
    for notice in "${notices[@]}"; do
        [[ -f $notice ]] || continue
        install -m 644 "$notice" "$work/licenses/$module/"
    done
done < "$work/modules"

scripts/release-notes.sh "$tag" > "$out/RELEASE_NOTES.md"

install_docs() {
    local docs_dir=$1
    mkdir -p -- "$docs_dir/docs"
    install -m 644 LICENSE README.md CHANGELOG.md CONTRIBUTING.md SECURITY.md \
        docs/installation.md "$out/RELEASE_NOTES.md" "$docs_dir/"
    install -m 644 docs/*.md docs/linux-dashboard.png "$docs_dir/docs/"
    cp -R "$work/licenses" "$docs_dir/third-party-licenses"
}

archive() {
    local name=$1
    tar --sort=name --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner \
        -C "$work" -cf - "$name" | gzip -n > "$out/$name.tar.gz"
}

for arch in amd64 arm64; do
    [[ ${selected[linux-$arch]+yes} ]] || continue
    name="$base-linux-$arch"
    root="$work/$name"
    mkdir -p "$root/bin"
    CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -mod=readonly -ldflags "$ldflags" -o "$root/bin/resetwatch" .
    install_docs "$root"
    install -Dm 644 "packaging/desktop/$app_id.desktop" "$root/share/applications/$app_id.desktop"
    install -Dm 644 "packaging/desktop/$app_id.appdata.xml" "$root/share/metainfo/$app_id.appdata.xml"
    install -Dm 644 packaging/desktop/resetwatch-autostart.desktop "$root/share/resetwatch/resetwatch-autostart.desktop"
    install -Dm 644 "assets/$app_id.png" "$root/share/icons/hicolor/256x256/apps/$app_id.png"
    install -Dm 644 packaging/systemd/resetwatch.service "$root/share/systemd/user/resetwatch.service"
    archive "$name"

    if [[ ${selected[deb]+yes} ]]; then
        debroot="$work/deb-$arch"
        mkdir -p "$debroot/DEBIAN" "$debroot/usr"
        cp -R "$root/bin" "$root/share" "$debroot/usr/"
        install -Dm 644 packaging/systemd/resetwatch.service "$debroot/usr/lib/systemd/user/resetwatch.service"
        rm -rf -- "$debroot/usr/share/systemd"
        docs_dir="$debroot/usr/share/doc/resetwatch"
        install_docs "$docs_dir"
        install -m 644 LICENSE "$docs_dir/copyright"
        gzip -nc CHANGELOG.md > "$docs_dir/changelog.gz"
        installed_size=$(du -sk -- "$debroot/usr" | cut -f1)
        (
            cd "$debroot"
            find usr -type f -print0 | sort -z | xargs -0 md5sum > DEBIAN/md5sums
        )
        cat > "$debroot/DEBIAN/control" <<CONTROL
Package: resetwatch
Version: $version
Section: utils
Priority: optional
Architecture: $arch
Installed-Size: $installed_size
Maintainer: ResetWatch contributors <travismills82@users.noreply.github.com>
Depends: ca-certificates, libgtk-4-1 (>= 4.8)
Homepage: https://github.com/travismills82/resetwatch-linux
Description: Public Codex and Claude announcement monitor
 GTK4 desktop dashboard, native notifications, and optional ntfy push
 notifications. Includes a user service and a diagnostic CLI.
CONTROL
        dpkg-deb --root-owner-group -Zxz --build "$debroot" "$out/$name.deb"
    fi

    if [[ ${selected[headless]+yes} ]]; then
        headless="$base-headless-linux-$arch"
        headroot="$work/$headless"
        mkdir -p "$headroot/bin"
        CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -mod=readonly -tags=headless -ldflags "$ldflags" -o "$headroot/bin/resetwatch" .
        install_docs "$headroot"
        install -Dm 644 packaging/systemd/resetwatch.service "$headroot/share/systemd/user/resetwatch.service"
        archive "$headless"
    fi

    if [[ $arch == amd64 && ${selected[appimage]+yes} ]]; then
        scripts/package-appimage.sh "$root" "$out/$base-linux-x86_64.AppImage" "$work"
    fi
done

if [[ ${selected[windows-amd64]+yes} ]]; then
    winroot="$work/$base-win-x64"
    mkdir -p "$winroot"
    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -mod=readonly -ldflags "$ldflags -H windowsgui" -o "$winroot/ResetWatch.exe" .
    install_docs "$winroot"
    find "$winroot" -exec touch -d "@$SOURCE_DATE_EPOCH" {} +
    (cd "$winroot" && TZ=UTC zip -Xq -r "$out/$base-win-x64.zip" .)
fi

(
    cd "$out"
    shopt -s nullglob
    artifacts=("$base"*.tar.gz "$base"*.deb "$base"*.AppImage "$base"*.zip)
    sha256sum -- "${artifacts[@]}" > SHA256SUMS
)
scripts/validate-packages.sh "$tag" "$out" "${!selected[@]}"
mv -T --no-clobber -- "$out" "$output"
if [[ -e $out ]]; then
    echo 'Another build has already created this output directory.' >&2
    exit 1
fi
printf 'Validated packages ready in %s\n' "$output"
