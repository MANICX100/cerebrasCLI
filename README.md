# cerebrasCLI

[![Release](https://img.shields.io/github/v/release/MANICX100/cerebrasCLI)](https://github.com/MANICX100/cerebrasCLI/releases/latest)
[![Test](https://github.com/MANICX100/cerebrasCLI/actions/workflows/test.yml/badge.svg)](https://github.com/MANICX100/cerebrasCLI/actions/workflows/test.yml)
[![Downloads](https://img.shields.io/github/downloads/MANICX100/cerebrasCLI/total)](https://github.com/MANICX100/cerebrasCLI/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/MANICX100/cerebrasCLI)](go.mod)
![Platforms](https://img.shields.io/badge/x86--64-Linux%20%7C%20Windows-blue)

Give Cerebras a coding task from a project directory. The agent can inspect files, edit them and run tests using a local shell. It sends command results back to the model until the model returns an answer or the task hits a limit.

**Commands run immediately without approval or sandboxing.** On Windows the agent requests administrator privileges through UAC. Declining UAC continues the task with your current permissions. Only run trusted tasks in an isolated environment where you can recover from destructive edits. Files, instructions embedded in projects and command output can influence subsequent actions. Your prompt and command results go to Cerebras. Keep unrelated credentials and private data out of the environment and workspace.

## Install

Linux x86-64 requires curl and doas. Substitute `sudo` for `doas` if needed.

```sh
(tmp=$(mktemp -d) && cd "$tmp" && curl -fsSLO https://github.com/MANICX100/cerebrasCLI/releases/download/v0.1.0/cerebras-linux-amd64 && echo 'c3953a06c6e87426f430ad8bce222f8478f4c08ebf61c804988a2308b220e365  cerebras-linux-amd64' | sha256sum -c - && doas install -Dm755 cerebras-linux-amd64 /usr/local/bin/cerebras && rm cerebras-linux-amd64 && rmdir "$tmp")
```

Windows x64 with [Scoop](https://scoop.sh/)

```powershell
scoop install https://raw.githubusercontent.com/MANICX100/cerebrasCLI/v0.1.0/cerebras.json
```

## Run a task

Create a [Cerebras API key](https://cloud.cerebras.ai/) and set `CEREBRAS_API_KEY` in your shell. For example, in Bash use `read -rs -p 'API key ' CEREBRAS_API_KEY && export CEREBRAS_API_KEY`. In PowerShell 7 use `$env:CEREBRAS_API_KEY = Read-Host -MaskInput 'API key'`. The agent removes this variable before starting commands.

```sh
cerebras "Fix the failing parser test and run the test suite"
cerebras -steps 12 -timeout 90s -model gpt-oss-120b "Add tests for empty input"
```

- Each invocation starts a new conversation. Each tool call runs in a fresh `/bin/sh` or `cmd.exe` in the starting directory. Chain dependent commands in one call. Background processes may be terminated when the shell exits.
- Commands and exit status appear on stderr and the summary on stdout. An elevated Windows process writes to the console, so redirection may be lost. If elevation fails or the elevated process lacks the key, execution continues as the caller.
- The default [tool-capable model](https://inference-docs.cerebras.ai/capabilities/tool-use) is `gpt-oss-120b`. Override it with `CEREBRAS_MODEL` or `-model`.
- Defaults are 40 API calls, three minutes per request and five minutes per command. Only the first 32 KiB of combined command output is returned. Long sessions can exceed model context or account limits. Ctrl+C stops the task. Completed edits remain in place.
- A successful exit means the model returned a final answer. Review the diff and check its test results.

## Build and test

Use Go 1.23 or newer. On Linux, `make build` cross-compiles both x86-64 executables and SHA256SUMS in dist. Run `go test -v ./...` and `go vet ./...` on each host. Tests use a local HTTP server and synthetic responses. See [verification notes](VERIFY.md).
