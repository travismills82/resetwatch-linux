# Security and privacy

Report security issues privately to the repository maintainer through GitHub private vulnerability reporting when available. Keep credentials and account identifiers out of public issues and diagnostic output.

ResetWatch reads public reset trackers and announcement feeds. Source operators can observe outgoing requests and IP addresses. When enabled, desktop and server mobile alerts send public event content and links to the configured ntfy server. ResetWatch requires no AI account credentials and contains no telemetry or advertising.

The [standalone Android preview](docs/android.md) polls public feeds directly and posts local notifications. It uses app-private settings and history with backup disabled. Notification content may appear on the lock screen according to Android settings. Exported documents, copied text and links opened in external apps leave the sandbox. The preview stores no ntfy topic or access token.

Android previews use a local signing key stored outside the checkout. Protect the private key and its password, including backups. Verify the APK signature and compare the SHA-256 certificate fingerprint with the expected signer before sideloading an update. Never distribute the signing files with an APK.

Linux stores settings and announcement history in private XDG directories. For authenticated ntfy, use an HTTPS server and an access token in a separate private file. Public ntfy topics are secret subscription addresses. Keep Linux configuration, Windows `%LOCALAPPDATA%\ResetWatch` files, token files, and exported device settings private. See the [configuration guide](docs/configuration.md).

Release archives include SHA-256 checksums. A checksum verifies archive bytes against the published manifest. Verify the download origin independently. Windows binaries are unsigned.
