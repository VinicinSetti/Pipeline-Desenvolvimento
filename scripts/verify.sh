#!/bin/sh
set -eu
cd "$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
unformatted="$(gofmt -l cmd internal prompts/embed.go tests)"
if [ -n "$unformatted" ]; then
  echo "Arquivos sem gofmt: $unformatted" >&2
  exit 1
fi
go mod verify
go vet ./...
go test -race ./...
go build -o bin/pipeline ./cmd/pipeline
go build -o bin/pipeline-server ./cmd/pipeline-server
./bin/pipeline help >/dev/null
echo 'Formatação, módulos, análise estática, testes com race detector e builds aprovados.'
