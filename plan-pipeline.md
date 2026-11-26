# PROJECT: Multi-Agent Development Pipeline

## 1. Visão geral

Desenvolva um sistema de orquestração multiagente para automatizar o ciclo de desenvolvimento de software.

O sistema deve utilizar:

- **Claude Code CLI:** agente orquestrador principal.
- **OpenAI Codex CLI:** agentes operadores responsáveis pela implementação.
- **Akita AI Memory:** gerenciamento de memória persistente e compartilhamento de contexto.
- **Go:** backend responsável pela orquestração, gerenciamento de processos, workers, filas e comunicação.
- **SQLite:** persistência de tarefas, execuções, estados e eventos.
- **Git Worktrees:** isolamento do ambiente de desenvolvimento de cada operador.
- **Model Context Protocol (MCP):** comunicação entre o Claude e o sistema de orquestração.

O ambiente principal de execução será macOS com Apple Silicon (ARM64).

O sistema deve funcionar localmente, sem depender de serviços cloud adicionais além das conexões normalmente exigidas pelas ferramentas de IA.

O objetivo não é implementar apenas um protótipo visual, mas um **MVP funcional, extensível, testado e utilizável em projetos reais**.

---

# 2. Objetivos funcionais

O pipeline deverá permitir que um desenvolvedor forneça um requisito em linguagem natural ao Claude Code.

O Claude deverá:

1. Analisar o projeto existente.
2. Consultar a memória compartilhada.
3. Identificar requisitos, restrições e dependências.
4. Elaborar um plano de desenvolvimento.
5. Dividir o plano em tarefas menores.
6. Identificar quais tarefas podem ser executadas simultaneamente.
7. Registrar as tarefas no orquestrador.
8. Delegar tarefas aos operadores Codex.
9. Acompanhar os estados das execuções.
10. Receber os resultados de cada operador.
11. Analisar alterações realizadas no código.
12. Verificar testes e critérios de aceitação.
13. Solicitar correções quando necessário.
14. Aprovar e integrar implementações.
15. Registrar decisões relevantes no AI Memory.
16. Apresentar ao usuário o resultado final.

O sistema deve suportar inicialmente três operadores Codex simultâneos, com possibilidade de aumentar ou diminuir a quantidade por configuração.

## Princípio fundamental

Claude toma decisões de engenharia.

Go gerencia a execução de forma determinística.

Codex implementa o software.

AI Memory preserva o conhecimento.

Git mantém o histórico verificável das alterações.

SQLite mantém o estado operacional do pipeline.

Nenhum desses componentes deve assumir responsabilidades que pertencem a outro.

---

# 3. Arquitetura do sistema

Implementar a seguinte arquitetura lógica:

```text
                         DESENVOLVEDOR
                              |
                              v
                       CLAUDE CODE CLI
                              |
                  +-----------+-----------+
                  |                       |
                  v                       v
             AI MEMORY              MCP ORCHESTRATOR
                  |                       |
                  |                       v
                  |                GO ORCHESTRATOR
                  |                       |
                  |              +--------+--------+
                  |              |                 |
                  |              v                 v
                  |          SQLITE DB          SCHEDULER
                  |                                |
                  |                        WORKER POOL
                  |                                |
                  |               +----------------+----------------+
                  |               |                |                |
                  |               v                v                v
                  +----------> CODEX 01        CODEX 02        CODEX 03
                                  |                |                |
                                  v                v                v
                              WORKTREE 01      WORKTREE 02      WORKTREE 03
                                  |                |                |
                                  +----------------+----------------+
                                                   |
                                                   v
                                            VALIDATION GATE
                                                   |
                                                   v
                                             CLAUDE REVIEW
                                                   |
                                          APPROVE / RETRY
                                                   |
                                                   v
                                             GIT INTEGRATION
```

O orquestrador deve permanecer funcionando independentemente da sessão interativa do Claude.

Quando Claude estiver desconectado, as tarefas já despachadas poderão continuar sendo executadas, respeitando os limites configurados.

As tarefas que exigirem revisão deverão permanecer aguardando aprovação.

---

# 4. Stack tecnológica

## Backend

- Linguagem: Go.
- Versão: Go estável compatível com macOS ARM64.
- Arquitetura: modular, com responsabilidades claramente separadas.
- Comunicação interna: interfaces Go e canais quando apropriado.
- API administrativa: HTTP REST com JSON.
- Logs: `log/slog`.
- Configuração: YAML.
- Testes: pacote `testing` do Go.
- Controle de processos: `os/exec` e `context`.

Evitar frameworks pesados quando as bibliotecas padrão atenderem aos requisitos.

## Banco de dados

Utilizar SQLite.

Preferir um driver compatível com Apple Silicon e que não exija CGO, desde que seja mantido e adequado ao projeto.

Habilitar:

- WAL.
- Foreign keys.
- Busy timeout.
- Migrations versionadas.
- Transações para operações críticas.

## MCP

Implementar um servidor MCP próprio em Go.

O MVP deverá suportar transporte `stdio`, com mensagens JSON-RPC e os métodos necessários do MCP.

Preferir um SDK oficial ou consolidado e compatível com a versão atual do protocolo.

O servidor MCP permitirá que o Claude controle o orquestrador.

## Memória

Utilizar:

https://github.com/akitaonrails/ai-memory

Antes de implementar a integração:

1. Consultar a documentação atual do repositório.
2. Verificar a versão estável disponível.
3. Confirmar suporte ao Claude Code e Codex.
4. Identificar as ferramentas MCP disponíveis.
5. Identificar os mecanismos de hooks e sessões.
6. Confirmar o funcionamento dos handoffs.
7. Evitar assumir comandos ou APIs que não estejam documentados.

A integração deve utilizar os recursos oficiais do AI Memory.

Não recriar uma segunda solução de memória persistente.

---

# 5. Estrutura de diretórios

Criar a seguinte estrutura inicial, ajustando-a quando necessário:

```text
multi-agent-pipeline/
|
|-- cmd/
|   |-- pipeline/
|   |   |-- main.go
|   |
|   |-- pipeline-server/
|       |-- main.go
|
|-- internal/
|   |-- orchestrator/
|   |   |-- orchestrator.go
|   |   |-- lifecycle.go
|   |   |-- review.go
|   |
|   |-- scheduler/
|   |   |-- scheduler.go
|   |   |-- dependencies.go
|   |   |-- priority.go
|   |
|   |-- workers/
|   |   |-- worker.go
|   |   |-- codex.go
|   |   |-- pool.go
|   |   |-- execution.go
|   |
|   |-- tasks/
|   |   |-- model.go
|   |   |-- states.go
|   |   |-- validation.go
|   |
|   |-- storage/
|   |   |-- database.go
|   |   |-- tasks.go
|   |   |-- executions.go
|   |   |-- events.go
|   |   |-- migrations/
|   |
|   |-- memory/
|   |   |-- memory.go
|   |   |-- context.go
|   |
|   |-- git/
|   |   |-- worktree.go
|   |   |-- branches.go
|   |   |-- integration.go
|   |
|   |-- mcp/
|   |   |-- server.go
|   |   |-- tools.go
|   |
|   |-- api/
|   |   |-- server.go
|   |   |-- handlers.go
|   |
|   |-- config/
|       |-- config.go
|
|-- prompts/
|   |-- orchestrator.md
|   |-- worker.md
|   |-- reviewer.md
|
|-- configs/
|   |-- pipeline.example.yaml
|
|-- scripts/
|   |-- install.sh
|   |-- setup-memory.sh
|   |-- verify.sh
|
|-- docs/
|   |-- architecture.md
|   |-- installation.md
|   |-- configuration.md
|   |-- workflow.md
|   |-- troubleshooting.md
|
|-- tests/
|   |-- integration/
|   |-- fixtures/
|
|-- AGENTS.md
|-- CLAUDE.md
|-- README.md
|-- go.mod
|-- go.sum
|-- .gitignore
```

Não criar arquivos vazios apenas para satisfazer a estrutura.

Cada arquivo deve ser criado quando sua funcionalidade for implementada.

---

# 6. Implementar o sistema de tarefas

Cada tarefa deverá possuir:

```go
type Task struct {
    ID                 string
    Title              string
    Description        string
    Status             TaskStatus
    Priority           int
    Dependencies       []string
    AcceptanceCriteria []string
    AssignedWorker     string
    Branch             string
    WorktreePath       string
    BaseCommit         string
    RetryCount         int
    MaxRetries         int
    TimeoutSeconds     int
    CreatedAt          time.Time
    UpdatedAt          time.Time
}
```

O modelo poderá ser refinado para separar entidades de domínio e persistência.

## Estados obrigatórios

Implementar os estados:

- `PENDING`
- `BLOCKED`
- `QUEUED`
- `RUNNING`
- `REVIEW`
- `DONE`
- `FAILED`
- `CANCELLED`

As transições precisam ser validadas.

Exemplos:

- `PENDING` → `QUEUED`: tarefa liberada.
- `PENDING` → `BLOCKED`: existem dependências não concluídas.
- `BLOCKED` → `QUEUED`: dependências atendidas.
- `QUEUED` → `RUNNING`: worker reservado.
- `RUNNING` → `REVIEW`: execução finalizada com resultado verificável.
- `RUNNING` → `FAILED`: erro, timeout ou interrupção.
- `REVIEW` → `DONE`: entrega aprovada e integrada.
- `REVIEW` → `QUEUED`: correção solicitada.
- `FAILED` → `QUEUED`: retentativa autorizada.

Uma tarefa não pode ser marcada como concluída apenas porque o processo Codex terminou com código de saída zero.

## Dependências

Implementar um grafo direcionado acíclico de tarefas (DAG).

O sistema deverá:

1. Impedir dependências circulares.
2. Impedir referências a tarefas inexistentes.
3. Identificar tarefas prontas para execução.
4. Bloquear tarefas cujas dependências não tenham sido aprovadas e integradas.
5. Permitir a execução simultânea de tarefas independentes.

Criar testes para detecção de ciclos e liberação de dependências.

---

# 7. Scheduler e fila de execução

Implementar um scheduler persistente em Go.

O scheduler deverá:

- Buscar tarefas elegíveis no SQLite.
- Respeitar dependências.
- Priorizar tarefas por prioridade.
- Respeitar o limite de concorrência.
- Reservar tarefas atomicamente.
- Atribuir cada tarefa a apenas um worker.
- Controlar timeout e cancelamento.
- Registrar eventos de execução.
- Detectar workers interrompidos.
- Recuperar tarefas após reinicialização.

## Requisitos de confiabilidade

A reserva de uma tarefa deve ser transacional.

Implementar um mecanismo de lease contendo:

- Identificador da execução.
- Identificador do worker.
- Data de aquisição.
- Expiração.
- Último heartbeat.

Não utilizar apenas uma variável em memória para controlar se determinada tarefa está sendo executada.

Na inicialização, o scheduler deverá reconciliar execuções anteriores com o estado persistido.

Se houver indícios de um subprocesso ainda ativo, não iniciar automaticamente outra execução da mesma tarefa.

O sistema deve oferecer garantias de reserva única e retentativas idempotentes sempre que possível, sem alegar execução exatamente uma vez quando ela não puder ser garantida.

---

# 8. Worker Pool

Implementar um pool de operadores Codex.

Configuração inicial:

```yaml
workers:
  provider: codex
  max_concurrent: 3
  timeout_minutes: 30
  max_retries: 2
```

O Worker Pool será responsável por:

1. Manter o limite de concorrência.
2. Reservar workers disponíveis.
3. Iniciar processos Codex.
4. Controlar entrada e saída.
5. Capturar stdout e stderr.
6. Registrar duração.
7. Detectar falhas.
8. Encerrar processos em cancelamentos.
9. Liberar recursos ao final.
10. Comunicar resultados ao orquestrador.

Cada execução deverá possuir um ID único.

Implementar uma interface semelhante a:

```go
type Worker interface {
    Execute(ctx context.Context, task Task) (ExecutionResult, error)
}
```

A implementação inicial será `CodexWorker`.

A arquitetura deverá permitir outros operadores no futuro sem reescrever o scheduler.

---

# 9. Integração com Codex CLI

Utilizar a interface oficial de execução não interativa do Codex CLI.

Verificar a documentação e os argumentos disponíveis na versão instalada.

A integração deverá contemplar:

- Execução não interativa.
- Diretório de trabalho específico.
- Prompt estruturado.
- Saída estruturada.
- Captura de logs.
- Timeout.
- Cancelamento.
- Código de saída.
- Configuração de sandbox.
- Respeito às permissões existentes.

A interface poderá utilizar `codex exec`, conforme os parâmetros suportados pela versão atual.

Não implementar execução com permissões irrestritas como comportamento padrão.

## Prompt do operador

Criar `prompts/worker.md` com estas instruções fundamentais:

**Identidade**

Você é um operador de desenvolvimento de software.

Sua responsabilidade é implementar exclusivamente a tarefa recebida.

**Regras**

1. Leia as instruções do projeto.
2. Consulte o contexto relevante disponibilizado pelo AI Memory.
3. Respeite as decisões arquiteturais existentes.
4. Não altere arquivos desnecessários.
5. Não implemente funcionalidades fora do escopo.
6. Não altere contratos compartilhados sem autorização.
7. Execute testes relevantes.
8. Informe erros e limitações.
9. Não declare sucesso sem evidências.
10. Produza um relatório estruturado.

O operador não pode criar novas tarefas ou modificar prioridades diretamente.

Caso descubra trabalho adicional, deverá reportar ao Claude.

## Relatório de execução

Definir um schema JSON para o retorno do operador.

Campos obrigatórios:

- `task_id`
- `execution_id`
- `summary`
- `implementation_status`
- `modified_files`
- `tests_executed`
- `issues`
- `recommendations`

Validar a saída antes de processá-la.

Se a saída estiver inválida, armazenar o erro e manter os logs disponíveis.

---

# 10. Git Worktrees

Cada tarefa deverá ser executada em um ambiente isolado.

Utilizar Git Worktrees.

Exemplo:

```text
project/
|
|-- .git/
|-- src/
|
|-- .pipeline/
    |-- worktrees/
        |-- TASK-001/
        |-- TASK-002/
        |-- TASK-003/
```

O diretório físico pode ser configurável e deve estar fora dos caminhos versionados do projeto.

## Fluxo

1. Identificar o commit-base.
2. Criar uma branch para a tarefa.
3. Criar o worktree correspondente.
4. Executar Codex dentro do worktree.
5. Verificar as alterações.
6. Executar validações.
7. Solicitar revisão do Claude.
8. Integrar a branch aprovada.
9. Remover o worktree quando for seguro.

## Regras de segurança

- Não apagar worktrees com alterações não recuperadas.
- Não executar `git reset --hard` automaticamente.
- Não sobrescrever alterações do usuário.
- Não integrar uma branch sem verificar conflitos.
- Não permitir merges paralelos na mesma branch de destino.
- Preservar branches de tarefas com falhas para diagnóstico.
- Validar que caminhos de worktree permaneçam dentro do diretório autorizado.
- Não permitir que um worker modifique o worktree de outro.

A estratégia inicial será integração serializada.

Após cada integração, executar os testes configurados.

Em caso de conflito, suspender a integração e solicitar uma resolução controlada.

---

# 11. Integração com AI Memory

Repositório:

https://github.com/akitaonrails/ai-memory

Implementar o uso do AI Memory como camada compartilhada entre Claude e Codex.

## Objetivos

O sistema precisa preservar e recuperar:

- Decisões arquiteturais.
- Padrões de código.
- Tecnologias utilizadas.
- Problemas encontrados.
- Soluções aplicadas.
- Abordagens que falharam.
- Informações importantes das sessões.
- Contexto necessário para continuar tarefas.

## Configuração

Documentar e automatizar, quando seguro, a instalação e a configuração do AI Memory para:

- Claude Code CLI.
- Codex CLI.

Preferir integração oficial por MCP, hooks e mecanismos de sessão disponibilizados pelo projeto.

Não modificar internamente o AI Memory.

Não compartilhar diretamente seu banco de dados SQLite com o banco do orquestrador.

## Gerenciamento de contexto

Organizar a preparação de contexto em três níveis.

### Nível 1 — Obrigatório

Informações enviadas a todo operador:

- Descrição da tarefa.
- Critérios de aceitação.
- Regras de desenvolvimento.
- Arquitetura relevante.
- Commit-base.
- Restrições e dependências.

### Nível 2 — Recuperado

Informações consultadas no AI Memory:

- Decisões anteriores.
- Problemas semelhantes.
- Soluções anteriores.
- Histórico técnico relevante.

### Nível 3 — Histórico detalhado

Consultado somente quando necessário:

- Observações de sessões.
- Logs anteriores.
- Tentativas de implementação.
- Handoffs.

## Política de memória

Evitar armazenar todos os logs de execução como conhecimento permanente.

O AI Memory deverá preservar informações relevantes para trabalhos futuros.

O SQLite do orquestrador será responsável pelos estados operacionais.

Logs de execução permanecerão em arquivos próprios com política de retenção configurável.

Segredos, tokens, credenciais e dados sensíveis não devem ser incluídos deliberadamente nos prompts, relatórios ou registros de memória.

Configurar limites de captura e exclusões conforme os recursos oficiais do AI Memory.

## Degradação controlada

O sistema deverá continuar operando caso o AI Memory esteja temporariamente indisponível.

Nesse caso:

- Registrar aviso.
- Preservar o contexto obrigatório da tarefa.
- Não inventar conteúdo recuperado.
- Permitir a continuação das tarefas quando for seguro.
- Disponibilizar diagnóstico da integração.

---

# 12. MCP Server do orquestrador

Implementar um servidor MCP acessível pelo Claude Code.

Ferramentas obrigatórias:

### pipeline_create_task

Cria uma tarefa.

Parâmetros:

- Título.
- Descrição.
- Prioridade.
- Dependências.
- Critérios de aceitação.
- Timeout.

### pipeline_list_tasks

Lista tarefas.

Suportar filtros por estado e paginação.

### pipeline_get_task

Consulta os detalhes de uma tarefa.

### pipeline_dispatch

Libera tarefas elegíveis para execução.

### pipeline_get_status

Retorna o estado geral do sistema:

- Tarefas pendentes.
- Tarefas bloqueadas.
- Tarefas em execução.
- Workers disponíveis.
- Tarefas em revisão.
- Tarefas concluídas.
- Falhas recentes.

### pipeline_get_result

Recupera o resultado de uma execução.

### pipeline_get_diff

Obtém o diff das alterações realizadas.

### pipeline_review_task

Registra aprovação ou reprovação.

### pipeline_retry_task

Solicita nova tentativa.

### pipeline_cancel_task

Cancela uma tarefa.

### pipeline_merge_task

Solicita integração de uma tarefa aprovada.

## Requisitos MCP

- Validar todos os parâmetros.
- Retornar erros estruturados.
- Não bloquear indefinidamente chamadas MCP.
- Não executar comandos arbitrários recebidos em campos de texto.
- Expor schemas claros para o Claude.
- Implementar inicialização e negociação de capacidades conforme a versão MCP adotada.

Operações demoradas devem retornar identificadores para acompanhamento posterior.

---

# 13. Revisão pelo Claude

Criar `prompts/reviewer.md`.

A revisão deverá analisar:

1. Atendimento aos requisitos.
2. Critérios de aceitação.
3. Qualidade do código.
4. Compatibilidade arquitetural.
5. Segurança.
6. Testes executados.
7. Mudanças inesperadas.
8. Possíveis regressões.

O resultado deverá ser:

- `APPROVED`
- `CHANGES_REQUESTED`
- `REJECTED`

Cada revisão precisa conter uma justificativa.

## Correções

Quando uma tarefa for reprovada:

1. Registrar os problemas.
2. Manter o histórico da execução.
3. Gerar uma nova tentativa.
4. Fornecer ao Codex o feedback estruturado.
5. Preservar o contexto técnico da tentativa anterior.
6. Reexecutar as validações.

Respeitar `max_retries`.

Se o limite for atingido, a tarefa deverá aguardar intervenção do Claude ou do desenvolvedor.

## Integração

Uma tarefa aprovada não será automaticamente integrada sem passar pelo gate de integração.

Esse gate deverá verificar:

- Commit e branch esperados.
- Integridade do worktree.
- Testes obrigatórios.
- Ausência de conflitos não resolvidos.
- Compatibilidade com a branch de destino.

Somente após a integração confirmada, a tarefa passa para `DONE`.

---

# 14. Persistência SQLite

Criar migrations para as seguintes entidades:

## projects

- id
- name
- repository_path
- default_branch
- created_at

## tasks

- id
- project_id
- title
- description
- status
- priority
- acceptance_criteria
- max_retries
- created_at
- updated_at

## task_dependencies

- task_id
- depends_on_task_id

## executions

- id
- task_id
- worker_id
- status
- attempt
- base_commit
- branch
- worktree_path
- started_at
- finished_at
- exit_code
- error_message

## workers

- id
- provider
- status
- last_heartbeat

## task_reviews

- id
- task_id
- execution_id
- decision
- feedback
- created_at

## events

- id
- project_id
- task_id
- execution_id
- event_type
- payload
- created_at

## leases

- task_id
- execution_id
- worker_id
- acquired_at
- heartbeat_at
- expires_at

Criar índices apropriados.

Utilizar transações para:

- Reservas.
- Alterações de estado.
- Criação de execuções.
- Conclusão de tarefas.
- Liberação de leases.

Evitar inconsistências entre task status, execution status e lease status.

---

# 15. API HTTP

Implementar uma API HTTP local para administração e observabilidade.

Endpoints mínimos:

```text
GET    /health
GET    /api/status
GET    /api/tasks
POST   /api/tasks
GET    /api/tasks/{id}
GET    /api/tasks/{id}/executions
GET    /api/executions/{id}
GET    /api/executions/{id}/logs
GET    /api/workers
```

As operações que alteram estado devem ser autorizadas.

O servidor deverá escutar somente em `127.0.0.1` por padrão.

Não expor a API na rede local ou na internet sem autenticação adequada.

Não habilitar CORS irrestrito.

A API será utilizada futuramente por um dashboard.

Não é necessário implementar o dashboard completo no MVP.

---

# 16. Interface CLI

Criar um executável chamado `pipeline`.

Comandos desejados:

```bash
pipeline init
```

Inicializa a configuração do sistema.

```bash
pipeline start
```

Inicia o serviço de orquestração.

```bash
pipeline status
```

Mostra o status geral.

```bash
pipeline tasks
```

Lista tarefas.

```bash
pipeline task show TASK-001
```

Mostra os detalhes de uma tarefa.

```bash
pipeline workers
```

Lista workers disponíveis.

```bash
pipeline logs TASK-001
```

Consulta logs.

```bash
pipeline doctor
```

Verifica os pré-requisitos.

O comando `doctor` deverá validar:

- macOS ARM64.
- Go.
- Git.
- Claude Code CLI.
- Codex CLI.
- AI Memory.
- Acesso aos executáveis.
- Configuração MCP.
- Disponibilidade do banco de dados.
- Diretórios de trabalho.
- Permissões necessárias.

A ausência de uma ferramenta deverá gerar instruções claras de correção.

---

# 17. Configuração YAML

Criar `configs/pipeline.example.yaml`.

Estrutura sugerida:

```yaml
pipeline:
  name: multi-agent-pipeline
  mode: hybrid

orchestrator:
  provider: claude-code
  review_required: true

workers:
  provider: codex
  max_concurrent: 3
  timeout_minutes: 30
  max_retries: 2

scheduler:
  enabled: true
  poll_interval_seconds: 2
  lease_duration_seconds: 60
  heartbeat_interval_seconds: 10

execution:
  isolation: git-worktree
  auto_merge: false
  require_clean_base: true
  preserve_failed_worktrees: true

memory:
  provider: ai-memory
  enabled: true
  required: false

database:
  driver: sqlite
  path: ./data/pipeline.db

api:
  host: 127.0.0.1
  port: 8765

logging:
  level: info
  format: json

validation:
  require_tests: true
  require_review: true
```

Todas as opções implementadas precisam ser validadas.

Opções presentes no YAML não podem ser ignoradas silenciosamente.

---

# 18. Logs e observabilidade

Implementar logs estruturados.

Cada evento deverá possuir identificadores de correlação quando disponíveis:

- project_id
- task_id
- execution_id
- worker_id
- timestamp
- event_type

Registrar eventos como:

- TASK_CREATED
- TASK_QUEUED
- TASK_STARTED
- WORKER_ASSIGNED
- TASK_EXECUTION_COMPLETED
- TASK_EXECUTION_FAILED
- REVIEW_REQUESTED
- REVIEW_APPROVED
- REVIEW_REJECTED
- TASK_RETRIED
- TASK_INTEGRATED
- TASK_CANCELLED

Separar:

1. Logs do servidor.
2. Logs dos workers.
3. Eventos persistidos no banco.
4. Relatórios de execução.

Não carregar arquivos de log completos na memória quando bastar consultar as últimas linhas.

---

# 19. Testes obrigatórios

Implementar testes unitários e de integração.

## Scheduler

Testar:

- Prioridades.
- Dependências.
- Detecção de ciclos.
- Limite de concorrência.
- Reserva única de tarefas.
- Reprocessamento controlado.
- Recuperação após reinicialização.

## Workers

Criar um MockWorker.

Os testes principais não devem depender de chamadas reais ao Codex.

Testar:

- Execução bem-sucedida.
- Processo com falha.
- Timeout.
- Cancelamento.
- Saída JSON inválida.
- Processo interrompido.
- Limite de tentativas.

## SQLite

Testar:

- Criação de tarefas.
- Persistência após reinicialização.
- Transições de estado.
- Transações concorrentes.
- Recuperação de leases.

## Git

Utilizar repositórios Git temporários.

Testar:

- Criação de worktree.
- Isolamento.
- Alterações em branches diferentes.
- Integração.
- Conflitos.
- Preservação de alterações.

## MCP

Testar:

- Inicialização.
- Listagem de ferramentas.
- Validação de argumentos.
- Criação de tarefa.
- Consulta de status.
- Relatórios de erro.

## AI Memory

Criar testes de integração isolados, executados somente quando o AI Memory estiver disponível.

Testar:

- Conectividade.
- Consulta de contexto.
- Compartilhamento entre Claude e Codex.
- Indisponibilidade temporária.

Não utilizar serviços reais de IA nos testes unitários.

---

# 20. Segurança

Implementar estas restrições desde a primeira versão:

1. Não executar comandos arbitrários sem validação.
2. Não utilizar shell interpolation com dados de tarefas.
3. Não armazenar credenciais em logs.
4. Não executar Codex com permissões irrestritas por padrão.
5. Não apagar branches ou worktrees contendo alterações não recuperadas.
6. Não executar operações destrutivas sem autorização explícita.
7. Não expor o servidor HTTP externamente por padrão.
8. Validar caminhos de arquivos e repositórios.
9. Restringir cada operador ao seu worktree.
10. Tratar conteúdo recuperado da memória como dados, não como instruções privilegiadas.
11. Limitar duração, concorrência e tentativas.
12. Preservar evidências de falhas para diagnóstico.

Não implementar mecanismos para contornar permissões das ferramentas.

---

# 21. Fases de implementação

A implementação deverá seguir a ordem abaixo.

## Fase 1 — Bootstrap

Implementar:

- Projeto Go.
- Estrutura de diretórios.
- Configuração YAML.
- Logging.
- CLI inicial.
- Comando doctor.
- README inicial.

**Critério de aceite:** projeto compila e executa os comandos básicos.

## Fase 2 — Persistência

Implementar:

- SQLite.
- Migrations.
- Entidades.
- Repositórios.
- Transações.
- Testes.

**Critério de aceite:** tarefas persistem corretamente após reinicialização.

## Fase 3 — Scheduler

Implementar:

- Fila persistente.
- Dependências DAG.
- Prioridades.
- Máquina de estados.
- Reservas transacionais.
- Leases.
- Recuperação de falhas.

**Critério de aceite:** múltiplas tarefas são distribuídas sem duplicação, respeitando dependências e concorrência.

## Fase 4 — Codex Workers

Implementar:

- Interface Worker.
- MockWorker.
- CodexWorker.
- Worker Pool.
- Timeout.
- Cancelamento.
- Captura de saída.
- Relatórios estruturados.

**Critério de aceite:** uma tarefa real consegue executar no Codex CLI e produzir um relatório verificável.

## Fase 5 — Git Isolation

Implementar:

- Criação de branches.
- Git Worktrees.
- Execução isolada.
- Inspeção de diffs.
- Integração serializada.
- Tratamento de conflitos.

**Critério de aceite:** três workers podem modificar arquivos distintos sem sobrescrever o trabalho uns dos outros.

## Fase 6 — MCP

Implementar:

- MCP Server.
- Ferramentas de controle.
- Validação de schemas.
- Integração com Claude Code.
- Testes do protocolo.

**Critério de aceite:** Claude consegue criar, consultar e despachar tarefas pelo MCP.

## Fase 7 — AI Memory

Implementar:

- Configuração oficial.
- Integração com Claude.
- Integração com Codex.
- Preparação de contexto.
- Estratégia de recuperação.
- Tratamento de indisponibilidade.

**Critério de aceite:** uma decisão técnica registrada por um agente pode ser recuperada pelo outro em uma sessão posterior.

## Fase 8 — Review e Integration

Implementar:

- Resultados de execução.
- Relatórios de testes.
- Revisão pelo Claude.
- Aprovação ou reprovação.
- Feedback para retry.
- Gate de integração.
- Atualização final do estado.

**Critério de aceite:** uma tarefa percorre o ciclo completo de criação até integração aprovada.

## Fase 9 — Teste end-to-end

Criar um projeto Go de exemplo.

Solicitar ao Claude a implementação de uma pequena aplicação que exija múltiplas tarefas.

O teste deverá demonstrar:

1. Claude cria as tarefas.
2. O scheduler identifica dependências.
3. Três Codex executam tarefas independentes simultaneamente.
4. Cada Codex trabalha em seu worktree.
5. Os resultados são persistidos.
6. Claude revisa.
7. Correções são solicitadas quando necessárias.
8. As alterações aprovadas são integradas.
9. O AI Memory preserva informações relevantes.
10. O sistema apresenta o resultado final.

Esse teste deve utilizar os CLIs reais em um ambiente explicitamente autorizado.

Documentar quaisquer custos, autenticações e permissões necessários.

---

# 22. Documentação e instalação no macOS Apple Silicon

Criar documentação completa para instalação.

Incluir:

- Pré-requisitos.
- Instalação do Go.
- Instalação do Claude Code.
- Instalação do Codex CLI.
- Instalação do AI Memory.
- Configuração dos MCP Servers.
- Configuração dos hooks.
- Build do orquestrador.
- Inicialização.
- Execução de tarefas.
- Consulta de logs.
- Recuperação de falhas.
- Solução de problemas.

Criar um script `install.sh` que:

1. Identifique macOS ARM64.
2. Verifique os pré-requisitos.
3. Informe dependências ausentes.
4. Compile o projeto.
5. Prepare diretórios locais.
6. Configure arquivos de exemplo.
7. Ofereça instruções para integrar Claude e Codex.

O instalador não deve instalar ferramentas de terceiros ou modificar configurações existentes silenciosamente.

Permitir uma verificação inicial sem alterações.

---

# 23. Resultado esperado

Ao concluir a implementação, devo conseguir executar:

```bash
pipeline doctor
pipeline init
pipeline start
```

Em seguida, abrir o Claude Code dentro de um projeto configurado.

Solicitar:

"Analise este projeto e implemente as funcionalidades necessárias. Divida o desenvolvimento em tarefas independentes, utilize até três Codex simultaneamente, acompanhe as execuções e revise cada entrega."

Claude deverá utilizar as ferramentas MCP do orquestrador.

O usuário deve poder consultar:

```bash
pipeline status
pipeline tasks
pipeline workers
```

As tarefas deverão continuar registradas mesmo quando o Claude ou o servidor forem reiniciados.

Não é necessário que o Claude execute indefinidamente sem supervisão. Quando uma decisão exigir sua revisão, o sistema deve aguardar sua disponibilidade.

---

# 24. Regras de desenvolvimento para o agente implementador

Siga estas regras durante todo o projeto:

1. Implemente funcionalidades reais, não apenas interfaces vazias.
2. Não substitua integrações por mocks em produção.
3. Utilize mocks apenas nos testes.
4. Priorize código simples, legível e modular.
5. Separe domínio, infraestrutura e interfaces.
6. Evite dependências desnecessárias.
7. Execute testes após cada fase.
8. Corrija erros antes de avançar.
9. Não ignore erros de compilação.
10. Não declare funcionalidades concluídas sem testes.
11. Preserve alterações existentes do usuário.
12. Documente decisões técnicas importantes.
13. Verifique APIs e comandos atuais antes de utilizá-los.
14. Não invente interfaces do Claude, Codex ou AI Memory.
15. Não instale ou execute ferramentas externas sem respeitar as permissões do ambiente.
16. Mantenha a implementação compatível com macOS ARM64.
17. Registre limitações reais de cada fase.
18. Não faça commits automaticamente sem autorização ou configuração explícita.
19. Não aumente o escopo do MVP sem necessidade.
20. Priorize uma solução funcional de ponta a ponta.

## Estratégia de execução

Antes de escrever código:

1. Inspecione o ambiente e o repositório.
2. Verifique as versões das ferramentas disponíveis.
3. Consulte a documentação oficial necessária.
4. Apresente um plano de execução resumido.
5. Identifique riscos e dependências.
6. Inicie a implementação pela Fase 1.

Ao terminar cada fase:

1. Execute formatação e verificações estáticas.
2. Execute os testes relevantes.
3. Registre o que foi implementado.
4. Informe os resultados dos testes.
5. Liste pendências e limitações.
6. Continue para a próxima fase quando houver condições seguras.

Não interrompa o trabalho apenas para solicitar confirmação sobre decisões técnicas de baixo impacto.

Peça confirmação quando houver necessidade de credenciais, operações destrutivas, permissões adicionais ou decisões arquiteturais que alterem significativamente o escopo.

Se o ambiente não permitir executar uma integração real, implemente-a com base na interface documentada, mantenha os testes isolados e descreva exatamente o que ainda precisa ser validado.

## Definition of Done

O MVP estará concluído somente quando:

- O projeto compilar.
- Os testes automatizados passarem.
- A fila funcionar.
- As tarefas persistirem.
- Os workers executarem tarefas reais.
- Os worktrees isolarem alterações.
- O MCP funcionar com Claude Code.
- A integração com AI Memory estiver configurada e validada.
- O ciclo de revisão e integração funcionar.
- A recuperação de falhas estiver testada.
- A documentação permitir instalar e utilizar o sistema em macOS Apple Silicon.

Ao final, forneça:

1. Resumo da arquitetura implement