# Estado da implementação

Implementação iniciada a partir de `plan-pipeline.md` em 2026-11-01, num diretório
sem repositório Git. Nenhum commit do projeto foi criado automaticamente.

| Fase | Implementado e exercitado | Limite de validação |
| --- | --- | --- |
| 1 — Bootstrap | Go, YAML estrito, slog, CLI, init/doctor, build e scripts | doctor reporta ferramentas ausentes, não as instala |
| 2 — Persistência | SQLite sem CGO, migrations, entidades, transações e reinício | testado com arquivos temporários reais |
| 3 — Scheduler | DAG, prioridades, reservas únicas, limite, leases, heartbeat e recuperação conservadora | sem garantia de exatamente uma execução |
| 4 — Workers | codex exec oficial, JSONL/schema, timeout, cancelamento e relatório | adapter testado com subprocessos de fixture; inferência real pendente |
| 5 — Git | worktrees isolados, snapshots, transporte de correções, candidato, conflitos e integração serial | testado com repositórios Git temporários reais |
| 6 — MCP | SDK oficial, stdio, negociação, 12 ferramentas e schemas validados | cliente SDK testado por stdio; sessão real Claude pendente |
| 7 — Memória | cliente MCP oficial, escopo explícito, consulta, limites, degradação e scripts de hooks | AI Memory não instalado; teste real opt-in ignorado |
| 8 — Revisão | decisões justificadas, feedback, orçamento de retry, aprovação do snapshot e gate com intenção durável | ciclo integrado testado com operador simulado |
| 9 — End-to-end | exemplo Go, requisito multitarefa e roteiro de aceite real; teste automático com três mocks | CLIs reais, TCP local e hooks aguardam ambiente autorizado |

Validações locais: `go mod verify`, `go vet ./...`, `go test -race ./...`, builds dos
dois binários e CLI help. As dependências vieram do cache Go existente para um
cache temporário de trabalho; não foi alterado o cache global do usuário.

A suíte cobre criação/persistência, reservas por conexões concorrentes,
prioridades, dependências, ciclos, orçamento de retries, revisão, isolamento,
conflitos, snapshot alterado, subprocessos com falha/timeout/cancelamento, JSON
inválido, três workers simultâneos, integração aprovada, recuperação/quarentena de workers e gates, intenção de merge após interrupção,
autorização HTTP, schemas MCP, memória indisponível e sanitização limitada de logs.

O sandbox de execução impede bind de portas locais. Por isso a API foi verificada
com requisições HTTP em memória e o MCP com pipes stdio reais para um subprocesso.
Isso valida o protocolo e os handlers, sem afirmar que o daemon TCP foi executado
neste ambiente. O driver/SQL e as operações Git executaram de fato.

Pendências para a Definition of Done integral: instalar/configurar AI Memory,
validar compartilhamento e hooks reais, autenticar os agentes e executar o
[roteiro end-to-end](real-e2e.md) com permissão de rede/processos e custos aceitos.
O estado atual é implementação funcional com testes isolados, não aceite real
com todos os fornecedores concluído.

## Configuração local em 2026-11-14

AI Memory 3.3.1 instalado para macOS ARM64 com checksums do instalador e do
arquivo de distribuição verificados. O setup oficial instalou o LaunchAgent,
autenticação por arquivo privado, MCP, hooks e skills para Claude Code e Codex,
preservando backups das configurações existentes. Healthcheck e memory_status
responderam com sucesso.

O teste real `TestRealAIMemoryCrossClientAndHandoff` passou contra o servidor
local autenticado: gravação, consulta por outro cliente e handoff. Escopo de
evidência preservado: `pipeline-tests/integration-f42ed594ad40e62895a5bcff`.

O projeto usa `.ai-memory.toml` e `pipeline.yaml` com escopo
`default/pipeline-desenvolvimento`, memória obrigatória e exclusões de captura.
Uma decisão técnica inicial foi gravada nesse escopo. O comando
`~/.local/bin/pipeline` carrega a credencial do arquivo privado no ambiente do
processo, sem embuti-la no launcher. O Codex usa a ponte oficial
`ai-memory mcp-bridge --no-session-id`, também sem token em sua configuração.
O MCP pipeline foi registrado no Claude para este diretório.

O diagnóstico confirmou AI Memory MCP, executáveis, YAML e escopo. O pipeline
não foi iniciado: este diretório continua sem repositório Git e commit inicial.
Nenhum commit foi criado. Os sete hooks do Codex aguardam confiança explícita
na interface (`/hooks`); os agentes precisam ser reiniciados para carregar as
integrações. Captura e handoff entre sessões reais, inferências com os três
workers e aceite integral continuam pendentes. As limitações históricas acima
descrevem a implementação inicial; esta seção registra a validação posterior.
