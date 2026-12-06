# Contributing

1. For substantial changes, open an issue first so we can agree on the behaviour.
2. Fork this repo, create a topic branch and keep the change focused.
3. Run `gofmt`, `go vet ./...` and `go test -race ./...`. Add a regression test where possible.
4. Open a pull request explaining what changed and what you tested. For UI or packaging changes, include the OS and architecture.

Use synthetic filenames and temporary folders in tests. Never include real indexes, preferences, credentials, private paths or unrelated personal files. Do not upload compiled app binaries in a PR. Please discuss index format changes before implementing them; indexes are shared across computers.
