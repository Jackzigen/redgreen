# redgreen

**Proof that a bugfix PR actually fixes the bug — red, green, and intact.**

`redgreen` takes a PR range (or any `base..head`), splits the diff into test
changes and source changes, and runs three phases in throwaway worktrees:

| Phase | Tree | Requirement | Catches |
|---|---|---|---|
| 🔴 **RED** | base + new tests | tests must **fail** (build errors count — the fix introduces new symbols) | "fixes" whose test passes before the fix |
| 🟢 **GREEN** | base + new tests + fix | tests must **pass** | fixes that don't |
| 🧷 **INTACT** | base tests on top of the fix | original tests must **still pass** | PRs that rewrite old tests to match broken code |

Everything is deterministic Git plumbing plus child processes. **No network,
no API keys, no LLM, no opinion.**

```console
$ redgreen verify
redgreen PROOF HOLDS  (base a941640a → head 6ec2c209)
  red     pass       1.194s   --- FAIL: TestAdd (0.00s)
  green   pass       702ms    ok  calc  0.463s
  intact  skipped             the PR adds new tests without touching existing ones
```

## Why

AI-written fixes flooded code review with a new failure mode: the *test* was
written to pass, not to expose the bug. Humans re-read every line; machines
couldn't. `redgreen` turns the oldest TDD rule — **watch it fail first** —
into a one-command, paste-into-the-PR proof:

```markdown
✅ redgreen: red/green proof holds
base a941640a → head 6ec2c209
| phase | result | detail |
|---|---|---|
| ✅ red | 1.2s | --- FAIL: TestAdd … |
| ✅ green | 0.7s | ok calc |
| ➖ intact | | only new tests |
```

## Install

```console
go install github.com/Jackzigen/redgreen/cmd/redgreen@latest
```

Prebuilt binaries on [Releases](https://github.com/Jackzigen/redgreen/releases).

## Usage

```console
redgreen verify [flags]

  --repo DIR          repository (default: current dir)
  --base REF          base ref   (default: merge-base with origin/main, else HEAD~1)
  --head REF          head ref   (default: HEAD)
  --test-cmd "CMD"    test command (default: detect go/pytest/cargo/vitest)
  --skip-intact       skip the reverse-poison phase
  --keep              keep throwaway worktrees for debugging
  --format FMT        text | json | markdown
```

Exit code: `0` proof holds, `1` proof failed, `2` redgreen itself errored
(no test files changed, no runner detected, patch conflicts…).

### In CI

`.github/workflows/redgreen.yml`:

```yaml
- uses: Jackzigen/redgreen@v0
  with:
    base: ${{ github.event.pull_request.base.sha }}
    head: ${{ github.event.pull_request.head.sha }}
```

## What it refuses to do

- No LLM calls, ever — results are 100% deterministic and offline.
- No history rewriting: single-commit and squash PRs verify as-is.
- No cross-commit bisect, no cloud dashboard, no "AI explains your failure".
- The runner probe is marker-file based (`go.mod`, `pytest.ini`, `Cargo.toml`,
  `package.json`) — anything else, pass `--test-cmd`.

## Part of the trustworthy-agent stack

- [`agy-guard`](https://github.com/Jackzigen/agy-guard) — sandboxed runner for
  local agent model calls (execution).
- `redgreen` (this) — dynamic proof the fix is real (verification).

## License

MIT
