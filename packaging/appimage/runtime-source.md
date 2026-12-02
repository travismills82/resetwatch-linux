# AppImage runtime and source

This image uses AppImage's stock type-2 runtime from release 20251108,
commit dd6cebedcbddde9c82f89b011e8e1d40b6e43868.
The runtime source archive includes the build instructions, static link
recipe, and patch for libfuse. Corresponding libfuse and squashfuse source
archives are included alongside it. The upstream recipe uses Alpine 3.21
for toolchain libraries. The runtime and library notices are in
`../third-party-licenses/appimage-runtime`.

The runtime and the ResetWatch payload can be modified independently.

1. Unpack `type2-runtime.tar.gz` and follow the included BUILD.md using
   the x86_64 Docker build. The pinned libfuse and squashfuse source archives
   are the same inputs named in the included dependency installation script.
2. Run the image with `--appimage-extract` to extract its AppDir.
3. Run appimagetool with the rebuilt runtime and the extracted payload.

   ```sh
   ARCH=x86_64 appimagetool --runtime-file /path/to/runtime-x86_64 \
       squashfs-root ResetWatch-custom.AppImage
   ```

The upstream runtime and build instructions are available in the
[AppImage type-2 runtime repository](https://github.com/AppImage/type2-runtime/tree/dd6cebedcbddde9c82f89b011e8e1d40b6e43868).
