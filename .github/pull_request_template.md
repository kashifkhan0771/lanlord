## What and why

<!-- What does this change, and why? Link the issue if there is one, e.g. "Fixes #12". -->

## Type

- [ ] New router driver, or a change to one
- [ ] New feature
- [ ] Bug fix
- [ ] Docs only

## Checklist

- [ ] `make lint` and `make test` pass.
- [ ] New behavior has tests.
- [ ] The UI shows plainly what works, what partly works and what does not.
- [ ] Comments, docs and UI text are plain English, with no em dashes.

**For drivers:**

- [ ] Every request the driver makes is in a fixture. No endpoint is guessed.
- [ ] Fixtures were cleaned with `lanlord report` or the recorder, and checked by hand: no passwords, cookies, tokens, serial numbers or full MAC addresses.
- [ ] Login is tried once and never retried.
- [ ] Every write is snapshotted first, so it can be rolled back.
- [ ] `Meta` is filled in, and `go generate ./...` was run with the result committed.

**For UI changes:**

- [ ] Screenshots below.

## Tested on

<!-- Router brand, model and firmware, or "demo only". -->
