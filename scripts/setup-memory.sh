#!/bin/sh
set -eu
mode="${1:---check}"
case "$mode" in --check|--apply) ;; *) echo 'Uso: scripts/setup-memory.sh [--check|--apply]' >&2; exit 2 ;; esac
if ! command -v ai-memory >/dev/null 2>&1; then
  echo 'AI Memory ausente. Instale a release oficial verificada: https://github.com/akitaonrails/ai-memory/releases' >&2
  echo 'Consulte docs/memory.md. Este script não baixa nem instala ferramentas.' >&2
  exit 1
fi
ai-memory --version
if [ "$mode" = --check ]; then
  echo 'Plano de integração (sem --apply, instaladores oficiais apenas exibem a configuração):'
  ai-memory install-mcp --client claude-code
  ai-memory install-hooks --agent claude-code
  ai-memory install-mcp --client codex
  ai-memory install-hooks --agent codex
  echo 'Para aplicar esse plano explicitamente: scripts/setup-memory.sh --apply'
else
  echo 'Aplicando MCP e hooks oficiais para Claude Code e Codex no usuário atual.'
  ai-memory install-mcp --client claude-code --apply
  ai-memory install-hooks --agent claude-code --apply
  ai-memory install-mcp --client codex --apply
  ai-memory install-hooks --agent codex --apply
  ai-memory doctor
fi
