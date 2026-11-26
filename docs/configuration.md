# Configuração

`pipeline --config caminho.yaml COMMAND` aceita o caminho em qualquer posição.
O padrão é `./pipeline.yaml`. Caminhos relativos são resolvidos a partir do YAML.
[pipeline.example.yaml](../configs/pipeline.example.yaml) fica em `configs/` e
usa `..` por esse motivo; `pipeline init` gera caminhos locais a partir da raiz.

O parser rejeita chaves desconhecidas, documentos YAML adicionais, valores fora
dos limites e opções que o MVP não suporta. Valores ausentes recebem padrões.

| Grupo | Comportamento |
| --- | --- |
| pipeline | `name` obrigatório, único modo `hybrid` |
| project | raiz Git `repository`; `branch` vazia detecta a atual |
| orchestrator | somente `claude-code`, revisão sempre exigida |
| workers | somente `codex`; executable configurável; 1–32 slots, padrão 3; timeout 1–1440 minutos; 0–20 retries |
| workers.sandbox | `workspace-write` ou `read-only`; nunca permissões irrestritas |
| scheduler | habilitação, polling, heartbeat e lease; lease ≥ três heartbeats |
| execution | somente git-worktree, auto_merge=false, base limpa e preservação de falhas obrigatórias |
| execution.allow_commits | padrão false; true autoriza commits apenas no gate explicitamente solicitado |
| memory | ai-memory, enabled/required, executable para doctor, URL MCP, workspace/project explícitos, timeout e orçamento de contexto |
| database | somente sqlite, caminho privado; um projeto por banco |
| api | IP loopback, porta 8765 por padrão, arquivo do Bearer token |
| logging | debug/info/warn/error; json/text; diretório, limite por captura e retenção em dias |
| validation | testes obrigatórios configuráveis; revisão sempre exigida; comandos argv e timeout por comando |

Exemplo de comandos de validação, definidos pelo administrador e nunca recebidos
como comandos shell em campos de tarefa:

```yaml
validation:
  require_tests: true
  require_review: true
  commands:
    - [go, test, ./...]
    - [go, vet, ./...]
  timeout_seconds: 300
```

Comandos são executados diretamente por `os/exec`; pipes, redirecionamentos e
expansões não são interpretados. Se precisar de uma sequência específica, use
um script versionado revisado. Seu conteúdo executa como código confiável.
Com `require_tests=true` e lista vazia, o gate falha de forma explícita.

O worktree deve ficar fora dos caminhos versionados e, se estiver dentro do
checkout, estar coberto por `.gitignore`. O daemon recusa symlinks ou caminhos
divergentes nos worktrees. Não use o diretório de um worker como root de outro.

`memory.required=false` permite continuar com aviso e contexto obrigatório se a
memória falhar. `required=true` bloqueia inicialização/execução sem consulta válida.
O token do AI Memory vem de `AI_MEMORY_AUTH_TOKEN` no ambiente do daemon. Não o
coloque no YAML ou no prompt. O token administrativo do pipeline fica em arquivo
separado e não é enviado ao worker.

`logging.max_bytes` limita cada captura de worker ou integração; o excesso é
drenado e descartado. Registros individuais acima de 64 KiB são omitidos.
`retention_days` remove logs expirados de execuções inativas a cada hora. Eventos,
relatórios e artefatos Git permanecem até limpeza administrativa. A pasta deve
ficar fora dos arquivos versionados. Logs do servidor vão para stderr e podem
ser redirecionados pelo gerenciador de serviços.

Reinicie o daemon após alterar configurações. Não há hot reload nem auto merge.
