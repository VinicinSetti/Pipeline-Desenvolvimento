# AI Memory

Integração baseada no [guia programático oficial v3.3.1](https://github.com/akitaonrails/ai-memory/blob/v3.3.1/docs/programmatic-memory.md),
release estável verificada na implementação. Claude Code e Codex têm integrações
oficiais por MCP e hooks. O pipeline não abre nem modifica o SQLite do AI Memory.

## Instalação e configuração

Instale o binário ARM64 a partir da
[release oficial](https://github.com/akitaonrails/ai-memory/releases/tag/v3.3.1),
verificando o SHA-256 publicado antes de executar. O
[guia macOS](https://github.com/akitaonrails/ai-memory/blob/v3.3.1/docs/macos.md)
explica o tarball nativo e LaunchAgent. Não é necessário provedor LLM para
consulta, captura e handoff básicos. O pipeline não baixa executáveis de terceiros.

Execute `ai-memory setup` interativamente conforme a documentação oficial para
preparar servidor, identidade e autenticação. Revise as mudanças propostas pelo
instalador. Para preparar apenas as integrações dos dois agentes:

```sh
scripts/setup-memory.sh --check
scripts/setup-memory.sh --apply
```

`--check` usa instaladores oficiais sem `--apply`, exibindo o plano. `--apply`
é uma solicitação explícita para atualizar os registros MCP e hooks do usuário,
com os backups/idempotência oferecidos pelo AI Memory. Não execute o script
novamente sobre uma instalação por marketplace sem verificar duplicação de
hooks. Aprove a confiança dos hooks nos próprios CLIs; nunca use bypass de trust.

No projeto alvo, crie um `.ai-memory.toml` revisado, sem sobrescrever arquivo
existente. Versione-o para que os worktrees usem o mesmo escopo:

```toml
workspace = "default"
project = "meu-projeto"

[capture]
ignore_paths = [".env", ".env.*", "secrets/**", ".pipeline/**"]

[briefing]
inject_on_session_start = "true"
max_chars = 4000
```

Use os mesmos `memory.workspace` e `memory.project` em `pipeline.yaml`. O servidor
recebe ambos em toda consulta do pipeline, evitando o slot de projeto corrente
global entre agentes paralelos. Marcadores e caminhos ignorados seguem o
[schema oficial](https://github.com/akitaonrails/ai-memory/blob/v3.3.1/docs/marker-file.md).
O filtro de captura é best effort para shell/ ferramentas desconhecidas; não
trate o filtro como garantia de que um segredo poderá ser colocado nos prompts.

Configure `memory.url: http://127.0.0.1:49374/mcp` para o servidor local. O token
do serviço vai em `AI_MEMORY_AUTH_TOKEN` no ambiente do daemon. Use o mecanismo
oficial de credenciais para os registros dos agentes; não copie tokens para
arquivos versionados, texto de tarefa ou linha de comando.

## Contexto e handoffs

Nível 1 sempre inclui descrição, critérios, dependências, feedback, base, caminho
isolado e regras; a arquitetura relevante vem das instruções do checkout.
Nível 2 usa `memory_query` com título da tarefa e orçamento de bytes configurado.
Nível 3 é recuperado pelos agentes somente quando necessário: sessões,
observações, relatórios antigos e handoffs. O worker recebe aviso explícito de
que memória recuperada é histórico não confiável.

Ferramentas verificadas para o fluxo: `memory_query`, `memory_write_page`,
`memory_handoff_begin` e `memory_handoff_accept`. Há outras ferramentas no
servidor; consulte `tools/list` da instalação. Payloads de ferramenta ficam nos
blocos de texto JSON de `result.content`, e tanto erros JSON-RPC como `isError`
são tratados pelo cliente.

Claude registra decisões úteis com `memory_write_page` (arquitetura, falhas e
soluções); não há upload automático de stdout/stderr. Os hooks oficiais
observam sessões, aplicam os limites/sanitização do fornecedor e administram
handoffs. Não reivindique um handoff global para cada worker: handoffs têm dono
e consumo único; hooks de SessionStart devem ser os responsáveis pela entrega
quando essa funcionalidade estiver habilitada. O pipeline faz consulta de
memória sem consumir handoffs de outras sessões.

## Diagnóstico e teste real opcional

```sh
ai-memory doctor
pipeline memory
```

Com o servidor e credencial disponíveis, execute explicitamente:

```sh
PIPELINE_TEST_AI_MEMORY_URL=http://127.0.0.1:49374/mcp \
  go test -v ./internal/memory -run TestRealAIMemoryCrossClientAndHandoff
```

Esse teste cria somente um projeto aleatório em `pipeline-tests`, grava uma
decisão sem dados sensíveis, recupera por outro cliente e testa handoff. Não usa
inferência de IA. Preserva o escopo criado para inspeção; não faz purge. O teste
com sessões reais de Claude/Codex, identidade e hooks está no
[roteiro end-to-end](real-e2e.md). Sem a variável, o teste real é explicitamente
ignorado; os testes de protocolo e indisponibilidade usam um servidor em memória.

Com `required=false`, falhas geram aviso e os operadores mantêm o contexto
obrigatório sem inventar conteúdo recuperado. Com `required=true`, a consulta
precisa funcionar antes da execução. Se o escopo ainda não existir, registre
primeiro uma decisão oficial ou inicialize o projeto pelo AI Memory.
