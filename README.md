# Noodle

Skill-based agent orchestration. Built in Go.

This is **noodle-cn**, a fork of [poteto/noodle](https://github.com/poteto/noodle) that keeps the Noodle experience identical while supporting coding agents beyond Claude Code and Codex: [OpenCode](https://opencode.ai) (`opencode run`), [dsh](https://github.com/deepseek-ai/dsh) (`dsh headless`), and Hermes Agent (`hermes chat`). Set them via `routing.defaults.provider` or per-order `"with"` routing, and point Noodle at the CLI with `[agents.opencode]` / `[agents.dsh]` / `[agents.hermes]`.

## Install

Give this to your agent:

```md
Install Noodle and set up this project. Follow the instructions at
https://raw.githubusercontent.com/poteto/noodle/main/INSTALL.md
```

Or follow the [getting started guide](https://noodle-run.github.io/noodle/getting-started) to set up manually.

## Docs

Full documentation lives at [noodle-run.github.io/noodle](https://noodle-run.github.io/noodle/).

## Contributing

```sh
pnpm build    # build
pnpm check    # lint + test + vet
```
