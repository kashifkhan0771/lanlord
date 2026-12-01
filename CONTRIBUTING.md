# Contributing to Lanlord

Thanks for helping. There are three common ways to contribute:

- **Add your router.** Follow [Capturing your router's web UI](docs/capturing-a-har.md)
  and open an "Add support for my router" issue. Lanlord's start page has a
  "Learn how to add yours" link that walks you through it.
- **Write a driver.** A driver is one Lua file, so you do not need to know
  Go. See [Writing a driver](docs/writing-a-driver.md).
- **Fix bugs or improve the app.** Open an issue first for anything large.

## Setup

You need Go (the version in `go.mod`) and
[golangci-lint](https://golangci-lint.run) v2.

```
make build    # builds ./lanlord
make test     # runs all tests
make lint     # runs golangci-lint
make run      # builds and starts the dashboard on http://127.0.0.1:7171
```

Without a supported router, click **Demo mode** on the start page. It runs a
fake router with its own database, so every screen can be tried safely.

The web UI is plain HTML, CSS and JavaScript in `web/static`, with no build
step. Edit a file, run `make build` again, and reload the page.

## Ground rules

These keep users' routers and data safe. A pull request that breaks one will
not be merged.

1. **Never guess endpoints.** Every request a driver makes comes from a real
   capture of that router.
2. **One login attempt.** Never retry a failed login. Routers lock the admin
   account after a few wrong tries.
3. **Snapshot before every write.** Every change Lanlord makes to a router can
   be rolled back.
4. **Be honest in the UI.** Show what works, what partly works and what does
   not. Never show a button that does nothing.
5. **Local and private.** Lanlord only listens on 127.0.0.1 and never uploads
   user data. Anything new that goes online needs a clear reason and, where
   it shares anything about the user, their consent first.
6. **No secrets in logs, fixtures or reports.** Use `internal/redact`.
   Router passwords live only in the OS keychain.

## Code style

- Run `gofmt` and `make lint`.
- Drivers are Lua files in `drivers/scripts`. Keep them close to the router's
  own requests, in the same order, and explain anything surprising.
- Write plain English in comments, docs and UI text. Short sentences, no
  marketing words, no em dashes.
- Comments explain why, not what.
- UI code builds the page with `h()` from `web/static/dom.js`. Data from the
  network always goes in as text, never as HTML.

## Pull request checklist

- [ ] `make lint` and `make test` pass.
- [ ] New behavior has tests. Drivers have a capture in `testdata/fixtures`
      and a checked `.expected.json` next to it.
- [ ] Fixtures were cleaned with `lanlord report` and checked by hand.
- [ ] If a driver's `meta` changed, `go generate ./...` was run and
      `SUPPORTED_ROUTERS.md` and `routers.json` are committed.

## Releasing (maintainers)

Push a version tag:

```
git tag v0.1.0
git push origin v0.1.0
```

The Release workflow runs the tests, builds the binaries for every platform
with the tag as their version, and publishes them with checksums on the
GitHub release for that tag. Watch it in the Actions tab. To try the build
locally without publishing anything, run `goreleaser release --snapshot --clean`.
