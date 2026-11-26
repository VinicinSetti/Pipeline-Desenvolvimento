# Interfaces e versões verificadas

Fontes consultadas em 2026-11-01. Interfaces foram implementadas a partir da
documentação e do help instalado; nenhuma API privada dos fornecedores foi usada.

| Componente | Versão/base | Fonte |
| --- | --- | --- |
| Go local | go1.26.5 darwin/arm64; módulo exige Go 1.26 | [Go downloads](https://go.dev/dl/) e `go version` |
| Git local | 2.55.0 | `git --version`, worktree/commit-tree/update-ref reais nos testes |
| Codex local | codex-cli 0.166.0 | `codex exec --help` e [modo não interativo oficial](https://developers.openai.com/codex/noninteractive) |
| Claude local | 2.1.282 | `claude mcp add --help` e [MCP oficial](https://code.claude.com/docs/en/mcp) |
| MCP Go SDK | v1.6.0 fixado, protocolo negociado até 2025-11-25 | [SDK oficial](https://github.com/modelcontextprotocol/go-sdk/tree/v1.6.0) e testes de stdio |
| SQLite | modernc.org/sqlite v1.57.0 | fonte do módulo verificada no cache, driver puro Go e testes reais |
| AI Memory | release estável v3.3.1, binário ausente no ambiente | [release](https://github.com/akitaonrails/ai-memory/releases/tag/v3.3.1), [uso programático](https://github.com/akitaonrails/ai-memory/blob/v3.3.1/docs/programmatic-memory.md), [instalação](https://github.com/akitaonrails/ai-memory/blob/v3.3.1/docs/install.md), [marcador](https://github.com/akitaonrails/ai-memory/blob/v3.3.1/docs/marker-file.md) |

Codex é invocado com `exec --sandbox workspace-write --cd ... --json
--output-schema ... --output-last-message ... -`. O prompt passa por stdin, sem
interpolação shell, flags de bypass ou permissão irrestrita. Roots extras e
diretórios temporários amplos são excluídos da política de escrita da execução.
Configurações e hooks existentes continuam sob controle dos CLIs.

O cliente de memória usa Streamable HTTP em `/mcp`, inicialização MCP, token
opcional no header e par workspace/project explícito. Consulta por `memory_query`;
gravação durável por `memory_write_page`. Os testes de handoff utilizam os métodos
documentados `memory_handoff_begin` e `memory_handoff_accept`. Nenhum comando de
memória não documentado é inferido a partir dos nomes de outras ferramentas.
