# Arquitetura

```text
Claude Code ── MCP stdio proxy ── HTTP local autenticado ── daemon Go
                                                           │
                       AI Memory MCP ◀── contexto ──── scheduler + SQLite
                                                           │
                                                    pool de Codex exec
                                                           │
                                                     Git Worktrees
                                                           │
                                    validação → REVIEW → gate serial → DONE
```

`cmd/pipeline` reúne inicialização, diagnóstico, cliente administrativo, daemon e
proxy MCP. `cmd/pipeline-server` oferece um executável dedicado para o daemon.
O proxy não inicia nem encerra o daemon quando Claude conecta/desconecta.

`internal/tasks` contém os modelos, validação do DAG e máquina de estados.
`internal/storage` executa migrations versionadas e operações críticas em
transações SQLite `IMMEDIATE`. WAL, foreign keys e busy timeout de cinco segundos
são configurados em cada conexão. A conexão de cada instância é serializada;
instâncias independentes continuam protegidas pelas transações do banco.

Os dados JSON preservam o modelo completo; colunas indexadas sustentam a fila e
entidades relacionais preservam dependências, execuções, revisões, eventos,
workers e leases. As mutações sincronizam as duas representações na mesma
transação. Cada banco atende um único repositório. O identificador do projeto
deriva do caminho canônico; mudar de projeto exige outro banco.

O scheduler só considera tarefas explicitamente despachadas. Dependências
precisam estar em `DONE`. Prioridade maior vence, com desempate por criação e ID.
A reserva escolhe tarefa e slot, grava execução, transiciona para `RUNNING` e
adquire o lease na mesma transação. Restrições únicas protegem tarefa, execução
e worker. Leases expirados **não** são reciclados cegamente.

`internal/workers.Worker` permite substituir o provedor sem alterar a fila. O
CodexWorker usa `codex exec`, JSONL, schema e arquivo da mensagem final. Não usa
shell para montar comandos a partir de tarefas. O processo inteiro tem timeout
e grupo Unix próprio; cancelamento encerra seus descendentes. Heartbeats
mantêm o lease. Falha ao renová-lo cancela o executor.

Antes de preparar o worktree ou iniciar subprocessos, grava-se PID `-1` como intenção de lançamento.
Após iniciar Codex ou um comando de validação, o PID real é persistido antes de prosseguir. Uma interrupção nessa
janela fica em quarentena. Na recuperação, PID/grupo ainda vivo ou intenção
ambígua preservam o lease. Reservas sem processo vivo viram `FAILED`; não existe
retry automático. Isso evita duplicação em situações observáveis, sem prometer
execução exatamente uma vez. PID reutilizado causa bloqueio conservador.

Um lock `flock` no diretório Git comum impede dois daemons sobre o mesmo
repositório. A integração tem um segundo lock e uma fila persistente própria.
Operações longas retornam `MERGE-*`. Operações interrompidas durante execução ficam `RUNNING` em quarentena e bloqueiam
novas integrações até `recover` confirmar que todos os processos pararam. Depois
são marcadas `FAILED` e permitem nova solicitação; a intenção de integração permanece no banco.

## Revisão e integração

Cada execução recebe branch e worktree exclusivos. O worker não tem autorização
para criar commits. O orquestrador registra head e tree após validar os testes;
`git add --all`/`write-tree` atuam somente nesse checkout dedicado e não criam
commit. A revisão aprova esse snapshot. Alteração posterior é rejeitada pelo gate.

O gate exige autorização local para commits e solicitação explícita de merge:

1. Verifica branch, caminho, diretório Git comum, head/tree aprovados e destino limpo.
2. Cria o commit da tarefa e um candidato em outro worktree a partir do destino.
3. Faz o merge somente no candidato. Conflitos preservam o candidato para inspeção.
4. Executa os testes configurados e exige candidato limpo.
5. Verifica que o destino não avançou e registra a intenção de integração no SQLite.
6. Avança o destino por `--ff-only`, verifica ancestralidade e executa os testes novamente.
7. Atualiza a ref da tarefa para o commit recuperável, grava `DONE` e remove o
   worktree da última tentativa apenas se o Git confirmar que está limpo.

Não há `reset --hard`, merge paralelo ou remoção forçada. Branches e tentativas
anteriores ficam preservadas. Um teste falho após o avanço do destino mantém
`REVIEW` e a intenção de integração. Nova solicitação revalida o commit existente;
não repete a implementação nem desfaz alterações automaticamente. Operações Git
manuais concorrentes não participam do lock: o usuário deve evitar escrever no
destino durante a integração.

## Fronteiras

Claude toma decisões; Go aplica regras determinísticas; Codex implementa; o AI
Memory mantém conhecimento. O banco operacional não contém uma cópia do banco
de memória. Logs não viram memória automaticamente.

Worktrees isolam alterações e o sandbox Codex restringe escrita ao checkout.
Não são uma barreira contra código deliberadamente hostil: objetos/configuração
Git são compartilhados e testes configurados executam como o usuário. O MVP
destina-se a repositórios e comandos de validação confiáveis. Não conceda roots
adicionais ou permissões irrestritas ao Codex para contornar falhas.

A API só aceita loopback, token privado e requisições sem Origin. Até leituras
administrativas exigem token; `/health` é a única exceção. Não há CORS aberto.
Logs têm limite por captura, sanitização de credenciais conhecidas e consulta
limitada a 64 KiB. A retenção remove apenas logs antigos de workers inativos;
relatórios, eventos, branches e worktrees de falha exigem gestão explícita.
