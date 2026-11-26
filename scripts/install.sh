#!/bin/sh
set -eu
cd "$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
mode="${1:---build}"
case "$mode" in --check|--build) ;; *) echo 'Uso: scripts/install.sh [--check|--build]' >&2; exit 2 ;; esac
if [ "$(uname -s)" != Darwin ] || [ "$(uname -m)" != arm64 ]; then
  echo 'AVISO: plataforma principal suportada: macOS ARM64.' >&2
fi
missing=0
for tool in go git claude codex ai-memory; do
  if command -v "$tool" >/dev/null 2>&1; then
    echo "OK: $tool"
  else
    echo "Ausente: $tool — veja docs/installation.md"
    missing=1
  fi
done
if [ "$mode" = --check ]; then
  echo 'Verificação concluída; nenhum arquivo ou configuração foi alterado.'
  exit "$missing"
fi
command -v go >/dev/null 2>&1 || { echo 'Instale Go antes de compilar.' >&2; exit 1; }
command -v git >/dev/null 2>&1 || { echo 'Instale Git antes de continuar.' >&2; exit 1; }
mkdir -p bin
go build -o bin/pipeline ./cmd/pipeline
go build -o bin/pipeline-server ./cmd/pipeline-server
echo 'Binários disponíveis em ./bin. Adicione esse diretório ao PATH se desejar.'
if [ ! -e pipeline.yaml ]; then
  ./bin/pipeline init
else
  echo 'pipeline.yaml existente preservado.'
fi
echo 'Revise a configuração; registre o MCP seguindo docs/installation.md.'
echo 'Nenhuma ferramenta de terceiros foi instalada e nenhum arquivo global foi alterado.'
