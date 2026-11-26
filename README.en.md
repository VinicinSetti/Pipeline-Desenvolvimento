# Multi-Agent Development Pipeline

[Português](README.md) | **English**

A local Go orchestrator that lets Claude Code plan and review tasks executed by
up to three Codex workers in Git worktrees. SQLite holds the queue and the
leases; AI Memory provides shared context through its official MCP interface.

The service runs independently of the Claude session. Deliveries stay in
`REVIEW` until they are explicitly reviewed; `DONE` requires a confirmed
integration and passing tests.

## Getting started

Requirements: Go 1.26+, Git, and authenticated Claude Code and Codex. The main
target is macOS on Apple Silicon. AI Memory is optional by default and required
to validate the full memory flow. See [installation](docs/installation.md).

```sh
scripts/install.sh --check
scripts/install.sh --build
export PATH="$PWD/bin:$PATH"
```

In a Git project that already has an initial commit:

```sh
pipeline init
# Ignore .pipeline/ and pipeline.yaml; keep/commit any existing changes.
# Configure validation.commands and the AI Memory scope in pipeline.yaml.
pipeline doctor
pipeline start
```

Run `start` in a dedicated terminal. To keep the process alive after closing
the terminal, use your service manager or `nohup`; see the documentation.
Initializing the pipeline does not create a Git repository or any commits in
the project.

Register the MCP proxy in Claude Code using absolute paths:

```sh
claude mcp add --transport stdio --scope local pipeline -- \
  /path/to/bin/pipeline --config /path/to/project/pipeline.yaml mcp
```

Use [the orchestrator prompt](prompts/orchestrator.md) in Claude. Setting
`execution.allow_commits: true` allows commits **only when an approved
integration is requested**. It defaults to `false`.

```sh
pipeline status
pipeline tasks --status REVIEW
pipeline workers
pipeline task show TASK-ID
pipeline logs TASK-ID
pipeline help
```

## Verification

```sh
scripts/verify.sh
```

The suite uses temporary repositories and simulated operators. It exercises
concurrent SQLite access, priorities, dependencies, three workers, review,
retry, integration, conflicts, cancellation, timeout, invalid JSON, recovery,
the API and MCP over `stdio`. No AI service is called by default.

The code was built and the `-race` tests passed on macOS ARM64. The API suite
uses an in-memory HTTP transport, because this environment's sandbox blocks
`listen` on local ports. Claude/Codex with real inference and an installed AI
Memory **still need external validation**; the [real run guide](docs/real-e2e.md)
covers authentication, permissions, possible costs and acceptance criteria. The
plan's full Definition of Done is not considered met before that validation.

## Documentation

The detailed documentation is in Portuguese:

- [Architecture, persistence and guarantees](docs/architecture.md)
- [Installation on macOS ARM64 and MCP](docs/installation.md)
- [YAML configuration](docs/configuration.md)
- [Task flow and review](docs/workflow.md)
- [AI Memory, hooks and handoffs](docs/memory.md)
- [Diagnostics and recovery](docs/troubleshooting.md)
- [Phase status and evidence](docs/implementation.md)
- [Testing with real CLIs](docs/real-e2e.md)

The verified external interfaces are listed in [sources and versions](docs/sources.md).
