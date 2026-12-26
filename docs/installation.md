# Install ResetWatch

For Android, follow the [Android preview guide](https://travismills82.github.io/resetwatch-linux/android.html). For Linux and
Windows, choose a package for your CPU from the [downloads page](https://travismills82.github.io/resetwatch-linux/#downloads).
For an unpublished candidate, use the package directory from the build.
Get `SHA256SUMS` from the same build. In these examples, replace `v1.1.0`
with your build's version and choose `amd64` or `arm64` as appropriate.

## Verify downloads

On Linux, verify the artifact you downloaded before opening it.

```sh
grep -F '  ResetWatch-v1.1.0-linux-amd64.deb' SHA256SUMS | sha256sum --check
```

When you downloaded the complete set, run `sha256sum --check SHA256SUMS`.
On Windows, run `Get-FileHash .\ResetWatch-v1.1.0-win-x64.zip -Algorithm SHA256`
in PowerShell and compare the hash of that file with `SHA256SUMS`.

## Ubuntu and Debian

```sh
sudo apt install ./ResetWatch-v1.1.0-linux-amd64.deb
```

APT installs GTK 4.8 or later and CA certificates as dependencies. Open
**ResetWatch** from the application launcher, or run `resetwatch`. The
package includes a systemd user unit and an opt-in XDG autostart entry.
The user service and desktop notifications use the session's D-Bus when
available. Tray visibility depends on a StatusNotifierItem host, such as
Plasma's system tray or GNOME with AppIndicator support.

To upgrade, install the new `.deb` the same way. Close and reopen the
dashboard if it is running. If you use the systemd user service, reload
its definition and restart it after the upgrade.

```sh
systemctl --user daemon-reload
systemctl --user try-restart resetwatch
```

Uninstall with `sudo apt remove resetwatch`. Before removal, disable any user
service and remove the autostart entry if you enabled it. User data remains
under the configured XDG locations.

## AppImage for x86_64

Install GTK 4.8 or later and CA certificates with the host's package manager.
For a graphical session, the image uses the host's GTK4, themes, fonts,
and desktop integration.

```sh
chmod +x ResetWatch-v1.1.0-linux-x86_64.AppImage
./ResetWatch-v1.1.0-linux-x86_64.AppImage
```

If FUSE is unavailable, use `--appimage-extract-and-run` or extract the
payload with `--appimage-extract` and run `./squashfs-root/AppRun`.
The image runs without a Go compiler. To upgrade, close the app and replace
the image. To uninstall, remove the image and any extracted AppDir. For a
persistently enabled user service, use an installed Debian or tarball binary
at a permanent path.

## Portable tarball

For the desktop archive, install GTK 4.8 or later and CA certificates. For the
headless archive, install CA certificates and use the commands under
[Headless operation](#headless-operation). Package manager names for GTK include
`libgtk-4-1` on Ubuntu, Debian and Mint, and `gtk4` on Fedora and Arch.
Power and desktop integration depend on your graphical session and installed
services. See the project's validation results for platforms tested.

```sh
tar -xzf ResetWatch-v1.1.0-linux-amd64.tar.gz
./ResetWatch-v1.1.0-linux-amd64/bin/resetwatch
```

For a per-user installation of the portable desktop build, install the binary
and optional launcher. If the session already includes `~/.local/bin` on
`PATH`, the supplied launcher can find the command.

```sh
cd ResetWatch-v1.1.0-linux-amd64
data_dir="${XDG_DATA_HOME:-$HOME/.local/share}"
install -Dm755 bin/resetwatch "$HOME/.local/bin/resetwatch"
install -Dm644 share/applications/io.github.travismills82.ResetWatch.desktop \
  "$data_dir/applications/io.github.travismills82.ResetWatch.desktop"
install -Dm644 share/icons/hicolor/256x256/apps/io.github.travismills82.ResetWatch.png \
  "$data_dir/icons/hicolor/256x256/apps/io.github.travismills82.ResetWatch.png"
```

For the next version, install the new files to the same locations and restart
ResetWatch. To uninstall, remove the installed files, the service and autostart
entry if you set them up, and the extracted package directory.

## Headless operation

The headless build requires a working network connection and the OS certificate
store. It can send ntfy notifications with no GTK runtime or graphical login.

```sh
tar -xzf ResetWatch-v1.1.0-headless-linux-amd64.tar.gz
cd ResetWatch-v1.1.0-headless-linux-amd64
./bin/resetwatch --version
./bin/resetwatch --daemon
```

Press Ctrl+C to stop the foreground process. To install and run as a user
service, use the included unit. The following installation points it at
the portable binary in `~/.local/bin`.

```sh
install -Dm755 bin/resetwatch "$HOME/.local/bin/resetwatch"
unit_dir="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
install -d "$unit_dir"
sed 's|^ExecStart=/usr/bin/resetwatch|ExecStart=%h/.local/bin/resetwatch|' \
  share/systemd/user/resetwatch.service > "$unit_dir/resetwatch.service"
systemctl --user daemon-reload
```

The Debian package provides a unit already and skips the portable unit
installation above. Start or enable the service after configuring ResetWatch.

```sh
systemctl --user start resetwatch
systemctl --user status resetwatch
systemctl --user reload resetwatch
systemctl --user restart resetwatch
systemctl --user enable resetwatch
journalctl --user -u resetwatch
```

To stop it and disable startup, run `systemctl --user disable --now resetwatch`.
Remove a manually installed unit and run `systemctl --user daemon-reload` if you
are uninstalling. Configuration and history stay under the configured XDG paths.

Systemd user services ordinarily depend on a running user manager. To keep the
service running after logout, a host administrator can authorize and enable
lingering with `loginctl enable-linger "$USER"`. Check the current setting with
`loginctl show-user "$USER" -p Linger`. Enabling the service does not enable
lingering automatically.

## Optional desktop startup on login

The XDG autostart desktop entry launches ResetWatch at graphical login. On a
tray-capable desktop it starts in the tray. It otherwise opens the dashboard.
For the Debian package, install the entry per user.

```sh
install -Dm644 /usr/share/resetwatch/resetwatch-autostart.desktop \
  "${XDG_CONFIG_HOME:-$HOME/.config}/autostart/resetwatch.desktop"
```

For the portable desktop archive, use
`share/resetwatch/resetwatch-autostart.desktop` from the archive in the same
command and keep the application on the graphical session's `PATH`. To
disable desktop startup, remove that user autostart file. If a user service
owns monitoring, the dashboard connects to it.

## Windows x64

Extract the ZIP to a permanent folder and launch `ResetWatch.exe` from that
folder. The executable is unsigned. Verify the checksum before opening it.
For upgrades, quit the running application, back up `%LOCALAPPDATA%\ResetWatch`,
and replace the application files. To uninstall, disable **Start with Windows
(tray)** in Settings, quit from the tray, and remove the extracted program
folder. Configuration and history remain in your Windows user profile.
