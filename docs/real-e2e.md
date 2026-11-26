# Aceite com CLIs reais (opt-in)

Este roteiro exige um terminal autorizado a criar processos e abrir porta
loopback, Claude/Codex autenticados e AI Memory configurado. As chamadas de
Claude e dos três Codex podem consumir assinatura, quotas ou créditos de API;
o custo depende dos modelos e do volume. Nenhum teste padrão inicia essas
inferências. A execução real não foi realizada no sandbox de implementação.

## Preparar um projeto descartável

Copie `tests/fixtures/go-app/` para um novo diretório fora deste checkout. Não
aponte o pipeline para um projeto de produção no primeiro aceite.

```sh
cd /caminho/do/exemplo-copiado
git init --initial-branch=main
git add .
git commit -m 'Base do teste de aceite'
pipeline init
```

Os comandos Git acima são ações explícitas do operador sobre uma cópia descartável.
Configure identidade Git se necessário. Crie e versione `.ai-memory.toml` com
workspace/project exclusivos e capture exclusions; use o mesmo escopo no YAML.
Confira os hooks oficiais de Claude/Codex e a confiança solicitada pelos CLIs.
Configure `execution.allow_commits: true`, testes `[go, test, ./...]`, três workers
e `memory.required: true`. Verifique que o escopo já possa ser consultado.

Registre o MCP conforme `installation.md`, depois execute:

```sh
pipeline doctor
pipeline start
```

## Executar com supervisão

Abra Claude Code nesse projeto. Forneça `prompts/orchestrator.md` e o requisito
de `requirement.md`. Permita explicitamente que use os até três Codex do projeto
descartável e que faça os commits de integração configurados. Mantenha as
aprovações normais das ferramentas; não use flags que ignorem sandbox/permissões.

Acompanhe `pipeline workers`, `pipeline tasks` e `pipeline status` em outro terminal.
Enquanto as três primeiras tarefas executam, confirme worktrees diferentes e
o estado `BLOCKED` da tarefa dependente. Feche uma sessão Claude durante execução
e confirme que o daemon continua. Reabra Claude para a revisão. Peça uma correção
a uma entrega, espere nova execução, revise e integre cada tarefa explicitamente.

Ao concluir, rode `go test ./...` e `go run ./cmd/demo` no destino. Confirme quatro
tarefas `DONE`, histórico de retry, relatórios persistidos e commits no Git.
Reinicie o daemon e confira os estados e relatórios novamente.

## Memória entre agentes

Na sessão Claude, registre uma decisão técnica sem dados sensíveis usando
`memory_write_page` no escopo desse projeto. Encerre a sessão para os hooks
publicarem o handoff. Abra Codex depois e confirme a recuperação com
`memory_query` e a entrega do handoff pelos hooks. Use uma sessão sequencial para
essa verificação, evitando consumir handoffs dos três workers paralelos.

O teste automatizado opt-in em `internal/memory` verifica dois clientes e o
protocolo de handoff; esse procedimento adicional verifica as sessões reais dos
fornecedores, suas configurações, autenticações e hooks.

## Evidências a registrar

- Versões dos três CLIs, Go, Git, configuração de sandbox e escopo de memória.
- IDs de tarefas/execuções e período com três workers ativos.
- Estado BLOCKED antes da integração e liberação posterior da dependente.
- Relatório JSON, diff, resultados de testes e revisão de cada entrega.
- Nova execução após correção e preservação da tentativa anterior.
- Operações `MERGE-*`, commits integrados e testes no destino.
- Recuperação de estados após reinício e continuação sem Claude conectado.
- Decisão recuperada em outra sessão/agente e evidência de handoff.

Não cole credenciais ou transcripts completos nesse registro. Se algum critério
falhar, mantenha a limitação registrada e não marque a Definition of Done completa.
