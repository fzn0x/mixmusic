## What it changes

<!-- What the pull request does, and why. Link the issue it closes. -->

## How it was checked

- [ ] `gofmt -l .` prints nothing, and `go vet ./...` passes for Linux and Windows
- [ ] `go test ./...` passes
- [ ] `bun run typecheck` passes
- [ ] `go run ./tools/registry -check` passes (for themes, whose contrast it measures, and plugins)
- [ ] What it shows and does keeps to [How the interface behaves](https://github.com/fzn0x/mixmusic/blob/main/CONTRIBUTING.md#how-the-interface-behaves): each state, there and back, with each setting that decides the same part, in every place it shows
- [ ] A change people will notice has its entry in `changelog.d/` (not CHANGELOG.md)
- [ ] Tried in the app; screenshots below for visible changes. What wasn't tried, and on which systems, is said here:

## Screenshots

<!-- For changes to the interface, or a new theme or plugin. -->
