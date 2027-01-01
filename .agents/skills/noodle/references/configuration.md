# Configuration Reference

Noodle reads `.noodle.toml` at project root. When no config file exists, `noodle start` uses sensible defaults.

## Minimal config

```toml
[routing.defaults]
provider = "claude"
model = "claude-opus-4-6"

[skills]
paths = [".agents/skills"]
```

## `mode`

Controls human oversight level: `auto` (full automation), `supervised` (human approves merges), `manual` (human triggers everything).

```toml
mode = "supervised"
```

## `[routing.defaults]`

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `provider` | string | `"claude"` | Agent provider (`"claude"`, `"codex"`, `"dsh"`, `"opencode"`, `"hermes"`) |
| `model` | string | `"claude-opus-4-6"` | Model identifier. Optional for `dsh`/`opencode`/`hermes` — those CLIs select their own configured model |

## `[skills]`

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `paths` | string[] | `[".agents/skills"]` | Directories to scan for SKILL.md files |

## `[concurrency]`

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `max_concurrency` | int | `4` | Maximum concurrent agent sessions |

## `[agents.claude]`

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `path` | string | `""` | Path to Claude CLI binary |
| `args` | string[] | `[]` | Extra CLI arguments for every invocation |

## `[agents.codex]`

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `path` | string | `""` | Path to Codex CLI binary |
| `args` | string[] | `[]` | Extra CLI arguments for every invocation |

## `[agents.dsh]`

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `path` | string | `""` | Directory containing the `dsh` binary (DeepSeek Harness) |
| `args` | string[] | `[]` | Extra CLI arguments for every invocation |

Runs `dsh headless --json -` with the task on stdin. Process runtime only.

## `[agents.opencode]`

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `path` | string | `""` | Directory containing the `opencode` binary |
| `args` | string[] | `[]` | Extra CLI arguments for every invocation |

Runs `opencode run --format json --auto` with the prompt on stdin. Process runtime only.

## `[agents.hermes]`

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `path` | string | `""` | Directory containing the `hermes` binary (Hermes Agent) |
| `args` | string[] | `[]` | Extra CLI arguments for every invocation |

Runs `hermes chat --format stream-json --oneshot --query-file - --yolo --accept-hooks` with the prompt on stdin. Process runtime only.

## `[runtime]`

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `default` | string | `"process"` | Default runtime: `"process"`, `"sprites"`, or `"cursor"` |

### `[runtime.process]`

Local process runtime. Runs agent CLIs as child processes.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `max_concurrent` | int | `4` | Maximum concurrent process sessions |

### `[runtime.sprites]`

Cloud sandboxes via sprites.dev.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `token_env` | string | `"SPRITES_TOKEN"` | Env var for Sprites API token |
| `base_url` | string | `""` | Custom API base URL |
| `sprite_name` | string | `""` | Name prefix for spawned instances |
| `git_token_env` | string | `"GITHUB_TOKEN"` | Env var for git auth |
| `max_concurrent` | int | `50` | Maximum concurrent sprite sessions |

### `[runtime.cursor]`

Cloud runtime using Cursor background agents.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `api_key_env` | string | `"CURSOR_API_KEY"` | Env var for Cursor API key |
| `base_url` | string | `""` | Custom API base URL |
| `repository` | string | `""` | Repository identifier |
| `max_concurrent` | int | `10` | Maximum concurrent Cursor sessions |

## `[server]`

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `port` | int | `3000` | Web UI server port |
| `enabled` | bool | auto | Start server (auto-starts in interactive terminals when omitted) |

## `[adapters.<name>]`

Adapters bridge external systems into the backlog. See https://poteto.github.io/noodle/concepts/adapters for the full guide.

| Field | Type | Description |
|-------|------|-------------|
| `skill` | string | Skill name this adapter extends |
| `scripts` | map | Named shell commands (`sync`, `add`, `done`, `edit`) |

```toml
[adapters.backlog]
skill = "backlog"

[adapters.backlog.scripts]
sync = "adapters/backlog-sync"
add = "adapters/backlog-add"
done = "adapters/backlog-done"
edit = "adapters/backlog-edit"
```
