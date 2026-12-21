---
name: envdiff
description: Snapshots, diffs, and validates local, CI, and Docker container environments (OS, runtimes/CLI tools, env vars, opt-in system packages, and host snapshots) with automatic secret redaction. Use instead of chaining ad-hoc env, docker exec env, uname, and version checks when debugging environment drift or local setup failures.
license: MIT
---

# envdiff

`envdiff` compares two or more environments (`local`, `docker://<container>`, or saved `.json` snapshots) and validates the local machine against `envdiff.yaml` requirements. Read-only except when writing `-o <file>` or running `envdiff init`; secret environment variables (`*SECRET*`, `*TOKEN*`, `*PASSWORD*`, `*API_KEY*`, `DATABASE_URL`, `*AUTH*`, `*DSN`, etc.) are redacted as `[REDACTED]` by default.

## Usage rules

1. Check `envdiff --version` first. If not installed, ask before installing via:
   - macOS / Linux (Homebrew): `brew install GBerghoff/tap/envdiff`
   - Nix: `nix run nixpkgs#envdiff`
   - Linux / macOS (shell): `curl -fsSL https://raw.githubusercontent.com/GBerghoff/envdiff/main/install.sh | sh`
   - Go (`1.26+`): `go install github.com/GBerghoff/envdiff/cmd/envdiff@latest`
2. Never pass `--no-redact` unless the user explicitly asks to expose raw secrets. Do not run raw `env` or `docker exec <container> env` when `envdiff` can compare or inspect redacted snapshots instead.
3. Because piped `envdiff compare` defaults to full indented JSON (embedding raw snapshots and unchanged fields), prefer `-c --diffs-only` (~100-250 tokens, single-line JSON with only summary counts and differing fields) or `--format cli` (plain text, ANSI auto-stripped on pipes). Note: `docker://foo` targets appear as `"docker:foo"` in `nodes` and `values` keys, and system `packages` are probed when declared in `envdiff.yaml` (`-f envdiff.yaml`).

## Common commands

| Case | Command |
|---|---|
| Diff local machine vs running container (JSON) | `envdiff compare local docker://my-app -c --diffs-only` |
| Diff local machine vs running container (text) | `envdiff compare local docker://my-app --format cli` |
| Diff two running containers | `envdiff compare docker://app-good docker://app-bad -c --diffs-only` |
| Diff local machine vs CI snapshot artifact | `envdiff compare local ci.json -c --diffs-only` |
| Multi-node outlier check (3+ targets) | `envdiff compare node1.json node2.json node3.json --format cli` |
| Validate local host against `./envdiff.yaml` | `envdiff check -c` (or `-f staging.yaml -c`) |
| Capture redacted local snapshot to disk | `envdiff snapshot -c -o local.json` |
| Render a saved snapshot or diff as Markdown | `envdiff render diff.json --md` |
| Generate starter `envdiff.yaml` | `envdiff init` |

## Exit codes and JSON shapes

- **Exit codes:** `0` on success (or all `envdiff check` requirements satisfied); `1` on invalid flags/targets, collection errors, or when `envdiff check` reports `failed > 0`. (`compare` exits `0` when differences are found; inspect `summary.different`.)
- **`envdiff compare <a> <b> -c --diffs-only`:** `{ schema_version, generated_at, nodes, errors, summary: { total_nodes, successful_nodes, failed_nodes, total_fields, equal, different, redacted }, diffs: { runtime, package, env, system } }` (omit `--diffs-only` to also include `snapshots` and equal fields).
- **`envdiff check -c`:** `{ results: [{ category, name, status, message, expected, actual, fix_hint }], passed, failed, warned }`.
- **`envdiff snapshot -c`:** `{ schema_version, snapshot_id, timestamp, hostname, collected_via, system, runtime, env, packages, network }`.
