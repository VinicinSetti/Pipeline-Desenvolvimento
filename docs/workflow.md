# Uso e revisão

Uma tarefa nasce `PENDING`. `pipeline dispatch` libera todas as pendentes atuais;
dependências incompletas deixam a tarefa `BLOCKED`. Dependências já integradas
permitem `QUEUED`, e a reserva atômica passa para `RUNNING`.

Um resultado válido e testes aprovados levam a `REVIEW`. Falhas, timeout e
interrupção levam a `FAILED`; cancelamento explícito leva a `CANCELLED` após o
encerramento do executor. Não há conclusão automática por exit code.

Criação manual, alternativa ao MCP:

```json
{
  "title": "Adicionar soma inteira",
  "description": "Crie pacote sum com função Add e testes, sem mudar outros contratos.",
  "priority": 10,
  "dependencies": [],
  "acceptance_criteria": ["Add soma inteiros positivos e negativos", "go test ./... passa"],
  "timeout_seconds": 600
}
```

Salve como arquivo fora dos caminhos versionados/checkout ou faça a criação via
MCP para não sujar a base. Então:

```sh
pipeline task create /tmp/sum-task.json
pipeline dispatch
pipeline status
pipeline tasks --status REVIEW
pipeline task show TASK-ID
pipeline diff TASK-ID
pipeline logs TASK-ID
```

Os IDs contêm prefixo e valor aleatório, não números sequenciais. Cada nova
tentativa tem outro `EXEC-*`, branch, logs e worktree. Os relatórios anteriores
continuam disponíveis. O snapshot da tentativa anterior, inclusive arquivos
novos/removidos não commitados, é transportado ao novo checkout sem fazer commit.
Feedback e resumo anterior são incluídos no prompt; logs detalhados ficam
disponíveis sob demanda, sem consumir contexto de todos os operadores.

## Revisão

```sh
pipeline review TASK-ID CHANGES_REQUESTED 'Inclua caso de soma negativa e execute os testes'
pipeline review TASK-ID APPROVED 'Critérios atendidos; diff e testes conferidos'
pipeline review TASK-ID REJECTED 'Contrato incompatível; requer rediscussão do escopo'
```

`CHANGES_REQUESTED` autoriza automaticamente uma tentativa de correção, dentro
do orçamento de `max_retries`. Ao esgotá-lo, a tarefa passa a `FAILED` e aguarda
intervenção. `REJECTED` também fica `FAILED`; retomar exige `retry` justificado.
`APPROVED` mantém `REVIEW` até integração. A revisão não dispara merge.

Para falhas técnicas:

```sh
pipeline retry TASK-ID 'Dependência local corrigida; reexecute os mesmos critérios'
pipeline cancel TASK-ID
```

Não há aumento remoto do limite de tentativas nem alteração arbitrária do DAG.
Quando o escopo mudar ou o orçamento acabar, Claude pode criar uma tarefa nova,
referenciando o histórico relevante.

## Integração

Após autorizar commits na configuração e reiniciar o serviço:

```sh
pipeline merge TASK-ID
pipeline result MERGE-ID
```

O comando retorna imediatamente o ID persistido. `pipeline result EXEC-ID` retorna
o relatório do worker; `pipeline result MERGE-ID` retorna o estado do gate.
`DONE` no gate confirma que a tarefa passou para `DONE`. A operação é serializada.
Não escreva na branch principal durante o gate.

Uma segunda solicitação durante o gate retorna a operação existente. Se o gate
falhar, leia seu erro e o arquivo `.pipeline/logs/EXEC-ID/integration-MERGE-ID.log`.
Worktrees candidatos com conflitos são preservados. Falhas depois do avanço do
destino exigem corrigir a causa dos testes e solicitar `merge` novamente, para
finalizar o commit persistido. Retry de implementação é recusado nessa situação.

## API administrativa

Todos os endpoints `/api/*` exigem `Authorization: Bearer <token privado>`,
inclusive consultas. O token não deve ir em URLs ou logs. POST exige JSON.

Endpoints mínimos do plano estão disponíveis, além de:

- `POST /api/tools/{nome}`: os mesmos comandos usados pelo MCP e CLI.
- `GET /api/operations/{id}`: acompanha integração assíncrona.
- `GET /api/memory`: consulta curta e diagnóstico do escopo.

`GET /api/tasks?status=REVIEW&limit=50&offset=0` aceita páginas de 1 a 200 registros.
Erros JSON incluem `error.code` e `error.message`. Corpos têm limite de 1 MiB;
as requisições administrativas possuem prazo finito. Não existe endpoint de shell.
