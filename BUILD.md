# Build Folder Finder

Build and test from the repository root. A supported Go release is recommended; the module minimum is Go 1.23.

```sh
go test -race ./...
go vet ./...
go build -trimpath -o FolderFinder .
```

Windows x64 and macOS cross-builds (Bash):

```sh
mkdir -p dist
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags='-s -w -H=windowsgui' -o dist/FolderFinder.exe .
for arch in arm64 amd64; do
  bundle="dist/darwin-$arch/FolderFinder.app/Contents"
  mkdir -p "$bundle/MacOS" "$bundle/Resources"
  cp packaging/macos/Info.plist "$bundle/"
  cp Artwork/FolderFinder.icns "$bundle/Resources/"
  CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" go build -trimpath -ldflags='-s -w' -o "$bundle/MacOS/FolderFinder" .
done
```

These commands do not sign or notarize builds. Cross-compiling does not verify native launch. The portable index format remains compatible with existing version 2 indexes.

## Artwork

`icon.svg` is embedded in the UI. `Artwork/` contains the native icon assets. The Windows object file contains only the compiled icon resource. To regenerate the native icons, install Pillow, render `icon.svg` as a 1024-pixel transparent PNG, then run `python3 make_icons.py /path/to/icon.png` from the repo root.
