# Contributing

Bug reports, ideas and pull requests are welcome. For anything large, open an
issue first so we can agree on the approach.

## Try it without the game

You need Go 1.27 or newer.

```
go vet ./...
go test ./...
go run ./cmd/versebridge mock      # a simulated game, passphrase "mock"
```

Tests must not need the real game or the network. Use the simulated game in
`internal/mockgame` and the made-up data in `internal/gamedata/testdata`.

## Rules that keep the project within CIG's terms

- **Nothing that controls the game.** Every tool is read-only.
- **Telemetry stays off by default**, is never written to disk, and goes only to
  the AI app that started Versebridge.
- **Free and non-commercial.** No ads, sponsorship or paid features.
- **No game files, artwork or logos** in the repository. Reference data is
  downloaded when the program runs.
- **Leave `third_party/starcitizen-sdk/` and `internal/scpb/` alone**, except to
  update them from a new SDK release as described in the README.

## Keep private things private

Issues and pull requests are public. Never post your telemetry passphrase,
player handle or raw telemetry. The output of `versebridge check` is safe to
share: it lists field names, never values.

## License

By contributing, you agree that your work is released under the project's
[MIT License](LICENSE). Don't copy in code whose license conflicts with MIT or
with CIG's terms, such as GPL code. See [LICENSING.md](LICENSING.md).
