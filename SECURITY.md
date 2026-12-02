# Security and privacy

Report security issues privately to the repository maintainer through GitHub private vulnerability reporting when available. Keep credentials and account identifiers out of public issues and diagnostic output.

ResetWatch reads public reset trackers and announcement feeds. Source operators can observe outgoing requests and IP addresses. Mobile alerts send public event content and links to the configured ntfy server. ResetWatch requires no AI account credentials and contains no telemetry or advertising.

Linux stores settings and announcement history in private XDG directories. For authenticated ntfy, use an HTTPS server and an access token in a separate private file. Public ntfy topics are secret subscription addresses. Keep Linux configuration, Windows `%LOCALAPPDATA%\ResetWatch` files, token files, and exported device settings private. See the [configuration guide](docs/configuration.md).

Release archives include SHA-256 checksums. A checksum verifies archive bytes against the published manifest. Verify the download origin independently. Windows binaries are unsigned.
