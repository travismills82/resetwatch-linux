# Build and publish ResetWatch

Run [CI](https://github.com/travismills82/resetwatch-linux/actions/workflows/ci.yml), review the validation report, and
complete the [Windows smoke-test checklist](windows-smoke-test.md).
Update the changelog and review release notes and checksums. Wait for the
repository owner's hands-on approval before publishing the first Linux
release.

## Build packages locally

Use Linux x86_64 and Go 1.27.5 or later. Install Bash, binutils, ca-certificates,
curl, desktop-file-utils, dpkg, file, Git, tar, gzip, xz, zip and unzip.
The builder uses the Go module checksums and verifies SHA-256 pins for
AppImage build inputs. Linux builds use a CGO-disabled toolchain and load
GTK4 dynamically for the desktop app. Packages require no Go compiler on
the target system.

```sh
scripts/package.sh v1.1.1 linux-amd64 linux-arm64 windows-amd64 deb appimage headless
scripts/validate-packages.sh v1.1.1 dist/v1.1.1 \
  linux-amd64 linux-arm64 windows-amd64 deb appimage headless
```

The local build writes to a new `dist/v1.1.1` directory. Set
`RESETWATCH_DIST_DIR` to choose a different new directory. Pass fewer
targets to build a subset. Linux architecture selections include portable
desktop archives. Debian and headless options apply to the selected Linux
architectures. The AppImage option requires x86_64.
See the [installation guide](installation.md) for download verification,
installation and uninstallation.

## Manually run a GitHub build

Open **Actions → Manual release → Run workflow** and choose the validated
ref. Enter a release version in `vMAJOR.MINOR.PATCH` format and select the
target architectures and package formats. The prerelease input controls
the release designation when publishing.

Leave **Publish GitHub release** unchecked to run mandatory CI checks,
validate packages, and upload the build outputs to the Actions run as a
downloadable artifact. Each build includes `SHA256SUMS` and
`RELEASE_NOTES.md`. Notes use the changelog and the commits since the most
recent desktop version tag in the selected ref's history. Android preview tags are skipped.

After the owner has approved the candidate for public release, rerun with
the approved ref, version, targets and **Publish GitHub release** selected.
The publishing job checks for the tag and release, allocates the new tag
atomically on the tested commit and uploads the validated files. A failed
attempt can leave its newly allocated tag in place. Investigate the failure
before manually removing a tag or allocating another version. A push,
including a tag push, only triggers CI.

## Android previews

[Android checks](https://github.com/travismills82/resetwatch-linux/actions/workflows/android.yml)
test the Kotlin code, run lint and build an unsigned preview for both ABIs when
the app or shared engine changes. No signing material is available to CI.

After validating a [locally signed build](android.md), compare the APK hash
and certificate with the tested build. Use a fresh tag matching the Android
version name, such as `v1.1.0-android.3`, on the tested commit. Publish the APK
and its own `SHA256SUMS` as a **prerelease** with the device results and known
limitations. Leave the latest stable desktop release unchanged. Never upload
the keystore, its password or a debug build.
