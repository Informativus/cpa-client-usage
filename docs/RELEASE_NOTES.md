CPA Client Usage v0.1.15

- Add macOS Intel (amd64) and Windows (amd64 and arm64) packages. Linux and macOS arm64 packages remain available.
- Fix SQLite file URLs for Windows drive-letter paths, including database filenames with spaces or #.
- Load and exercise the native library on all six build platforms before publishing. Linux builds retain the Debian 12 / glibc 2.36 baseline.

Download the archive matching your CPA server and verify it against checksums.txt. Each archive contains the matching plugin library at its root (client-usage.dylib, client-usage.so, or client-usage.dll).
