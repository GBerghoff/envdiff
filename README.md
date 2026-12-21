![envdiff](assets/banner.png)

# envdiff

[![CI](https://github.com/GBerghoff/envdiff/actions/workflows/ci.yml/badge.svg)](https://github.com/GBerghoff/envdiff/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/GBerghoff/envdiff.svg)](https://pkg.go.dev/github.com/GBerghoff/envdiff)
[![codecov](https://codecov.io/gh/GBerghoff/envdiff/graph/badge.svg)](https://app.codecov.io/gh/GBerghoff/envdiff)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](https://opensource.org/licenses/MIT)
[![Release](https://img.shields.io/github/v/release/GBerghoff/envdiff)](https://github.com/GBerghoff/envdiff/releases/latest)
[![Platform](https://img.shields.io/badge/platform-linux%20%7C%20macos%20%7C%20windows-lightgrey)](https://github.com/GBerghoff/envdiff/releases)
[![Featured on trmn](https://www.trmn.sh/badge/envdiff.svg)](https://www.trmn.sh/tools/envdiff?utm_source=badge)

> "It works on my machine" → "Show me exactly why."

Compare any two environments and get a precise, categorized diff of everything that could possibly matter.

## Why envdiff?

Unlike running `diff <(env)` or manual comparison:

- **Structured comparison** - Categorizes by system, runtime, env vars, network
- **Auto-redaction** - Secrets detected and hidden automatically
- **Declarative validation** - Define requirements in YAML, validate anywhere
- **Multiple formats** - JSON, CLI, Markdown outputs
- **CI/CD ready** - Exit codes and JSON for automation

## Install

```bash
# Homebrew (macOS/Linux)
brew install GBerghoff/tap/envdiff

# Nix (nixpkgs)
nix run nixpkgs#envdiff
# or: nix-shell -p envdiff

# Quick install (Linux/macOS)
curl -fsSL https://raw.githubusercontent.com/GBerghoff/envdiff/main/install.sh | sh

# Go install
go install github.com/GBerghoff/envdiff/cmd/envdiff@latest

# Agent skill (Claude Code, Codex, Cursor, Antigravity)
npx skills add GBerghoff/envdiff

# Or download binary directly from releases
# https://github.com/GBerghoff/envdiff/releases
```

## Quick Start

```bash
# Take a snapshot of your environment
envdiff snapshot -o local.json

# Check your environment against requirements
envdiff init                    # Create envdiff.yaml template
envdiff check                   # Validate against requirements

# Compare your live environment against a snapshot or Docker container
envdiff compare local ci.json
envdiff compare local docker://my-app

# Compare two saved snapshots (auto-renders in a terminal, JSON when piped)
envdiff compare local.json ci.json
envdiff compare local.json ci.json --format md
```

## Commands

### `envdiff snapshot`

Capture your environment to JSON.

```bash
envdiff snapshot                    # JSON to stdout
envdiff snapshot -c                 # Single-line compact JSON
envdiff snapshot -o local.json      # Save to file
envdiff snapshot --format cli       # Pretty terminal output
envdiff snapshot --file custom.yaml # Use custom runtimes from config
envdiff snapshot --no-redact        # Include secret values
```

**What's captured:**
- System info (OS, arch, kernel, memory, CPU)
- Runtime versions (go, node, python, docker, etc. + custom ones)
- Environment variables (secrets auto-redacted)
- Network info (/etc/hosts, listening ports)

### `envdiff compare`

Compare two or more snapshots or live targets (`local`, `docker://<container>`). Output automatically renders in pretty CLI format when run in an interactive terminal, and JSON when piped or written with `-o`.

```bash
envdiff compare local ci.json                   # Live machine vs saved snapshot
envdiff compare local docker://my-app           # Live machine vs running Docker container
envdiff compare local docker://my-app -c --diffs-only # Single-line JSON with only differing fields
envdiff compare local.json ci.json              # Two snapshots
envdiff compare local.json ci.json staging.json # Multiple snapshots
envdiff compare local.json ci.json --format md  # Markdown output (cli, md, json)
envdiff compare local.json ci.json -o diff.json # Save diff to file
```

### `envdiff render`

Render JSON snapshots or diffs for humans.

```bash
envdiff render snapshot.json        # CLI output
envdiff render diff.json --md       # Markdown output
```

### `envdiff check`

Validate your environment against `envdiff.yaml`.

```bash
envdiff check                       # Use ./envdiff.yaml
envdiff check --file staging.yaml   # Custom config
envdiff check --json                # JSON output
envdiff check -c                    # Single-line compact JSON
envdiff check --quiet               # Exit code only (for CI/hooks)
```

### `envdiff init`

Create an `envdiff.yaml` template.

```bash
envdiff init                        # Create ./envdiff.yaml
envdiff init --force                # Overwrite existing
```

## Configuration

`envdiff.yaml` defines your environment requirements. **Note:** `envdiff check` only probes the runtimes explicitly listed here to keep your validation focused and relevant to your baseline.

```yaml
runtime:
  go: ">= 1.21.0"
  node: ">= 18.0.0"
  python: ">= 3.10.0"
  docker: "*"              # any version

env:
  required:
    - DATABASE_URL
    - AWS_PROFILE

  expected:
    NODE_ENV: development

  ignore:
    - TERM
    - SHELL
    - "*_SESSION*"

# Verify presence of system-level packages
packages:
  - build-essential
  - git
  - libssl-dev

# Add custom tool probing for tools not supported by default
custom_runtimes:
  - name: my-internal-tool
    command: internal-cli
    args: ["--version"]
    regex: "v(\\d+\\.\\d+)"

fix:
  node:
    missing: "brew install node@20"
    wrong_version: "nvm use 20"
```

## Example Output

### Snapshot (CLI)

![envdiff snapshot](assets/snapshot.gif)

### Diff (CLI)

![envdiff diff](assets/diff.gif)

### Check

![envdiff check](assets/check.gif)
