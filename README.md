# Folder Finder

<img src="Artwork/FolderFinder.svg" width="96" alt="Folder Finder icon">

A portable folder indexer for Windows and macOS. Index a folder once, then search its file and folder names without rescanning. The interface opens in your browser, but runs on your computer.

## What it does

- Reopen recently used and favourite folders, including saved indexes.
- Search by name, partial words or similar spellings, and filter by file type, extension or modified date.
- Add newly discovered paths without rebuilding the whole index. Use **Full rebuild** for moves, deletions and changed dates.
- Pause a scan and resume it after restarting. Your previous finished index stays searchable while a new scan runs.

## Run from source

Install a supported version of [Go](https://go.dev/dl/) (module minimum: 1.23). No third-party Go modules are required.

```sh
go run .
```

Choose or paste a folder path, select **Build index**, then search. Use **Quit app** to stop the local server. Pass `--no-browser` to open the printed local URL yourself. See [build instructions](BUILD.md) for cross-compiling and creating macOS bundles.

## Where your data lives

The finished index and any paused scan are stored in `.folderfinder` inside the chosen folder. They include file and folder names, relative paths and available timestamps, not file contents. Anyone with access to a shared index may be able to read that metadata. Recent and favourite folder paths stay in your user configuration directory. The app does not upload these files.

Only index folders you trust. Do not expose the local port, share the printed session URL, or attach real indexes or folder paths to bug reports.

## Contribute

Issues and pull requests are welcome. Start with [CONTRIBUTING.md](CONTRIBUTING.md). Please report security issues privately using [SECURITY.md](SECURITY.md).
