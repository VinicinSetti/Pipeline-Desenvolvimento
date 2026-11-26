# Diagnóstico e recuperação

**`pipeline doctor` reporta AI Memory ausente.** Instale a release ARM64 oficial
e siga `docs/memory.md`. O pipeline consegue executar com memória opcional; o
fluxo completo do plano exige validá-la. O doctor continua reportando a ausência
do binário como pré-requisito incompleto.

**Repositório inexistente ou sem commit.** `pipeline init` prepara configuração,
não histórico Git. Aponte `project.repository` para um checkout existente e
crie o commit inicial manualmente. Não inicialize ou faça commits do trabalho
do usuário automaticamente.

**Base suja.** Arquivos não rastreados também impedem dispatch/integração. Confira
`git status`; versione instruções necessárias e ignore `.pipeline/`/`pipeline.yaml`.
Preserve alterações do usuário. Não há stash/reset automático.

**Outro daemon controla o repositório.** O lock é de processo, não apenas um arquivo
sentinela. Verifique os daemons ativos e encerre o correto com SIGTERM. Não remova
o arquivo de lock para tentar contornar um processo vivo.

**`RUNNING` após reinicialização.** Consulte a execução e seus PID, worker e lease.
PID/grupo ainda ativo ou PID `-1` (janela de lançamento ambígua) fica em quarentena,
mesmo se o lease expirar. Não haverá outra execução dessa tarefa automaticamente.
Inspecione o processo com `ps -p PID -o pid,ppid,pgid,command`, os logs e os filhos.
Identifique e encerre processos remanescentes conforme suas permissões. Apenas
depois de confirmar que todos pararam:

```sh
pipeline recover TASK-ID --confirm-process-stopped
pipeline retry TASK-ID 'Execução anterior encerrada e ambiente conferido'
```

O recovery não mata PIDs desconhecidos e não apaga evidências. PIDs positivos
ainda vivos são recusados; o sentinel ambíguo depende da confirmação humana.
Um PID reutilizado fica bloqueado conservadoramente. Reservas interrompidas
antes de lançar processos são convertidas para `FAILED` na inicialização.

**Integração RUNNING após reinício.** O gate interrompido fica em quarentena e
bloqueia novas integrações para evitar dois processos escrevendo no mesmo destino.
Inspecione subprocessos de validação/Git e os candidatos preservados. Depois de
confirmar que todos pararam, execute `pipeline recover TASK-ID
--confirm-process-stopped` e solicite `pipeline merge TASK-ID` novamente. A intenção
de commit persistida permite concluir uma integração que já avançou o destino.
Recovery é recusado se o gate estiver ativo no servidor atual. Se a tarefa já
estiver DONE e apenas a operação ficou RUNNING, a mesma confirmação finaliza a
operação sem repetir o merge.

**Timeout/cancelamento.** O grupo completo do processo Codex é encerrado e a
tarefa recebe estado terminal apropriado. `pipeline cancel` de uma execução local
retorna pedido de cancelamento; aguarde a transição persistida antes de agir.
Uma tarefa `CANCELLED` é terminal; crie nova tarefa se o escopo deve ser retomado.

**Relatório inválido ou exit 0 sem revisão.** Consulte `pipeline result EXEC-ID`
e `pipeline logs TASK-ID`. O último JSON bruto permanece no diretório privado de
logs e a mensagem de erro fica no SQLite. Não corrija o status no banco. Aplique
feedback e solicite retry. O relatório precisa ter todas as listas e IDs corretos.

**Testes não definidos.** Configure `validation.commands` como arrays argv. Um
worker não pode declarar que executou os testes para dispensar o gate real.
Testes são repetidos no candidato de integração e no destino após o merge.

**Conflito de integração.** A operação `MERGE-*` falha com o caminho do candidato
preservado; o destino não é alterado por conflitos. Inspecione o candidato e
defina uma resolução controlada com Claude. Não force merge nem apague worktrees.
Uma correção pode ser solicitada à tarefa, incorporando o contexto do conflito.

**Testes falham após avanço do destino.** A tarefa fica `REVIEW`, com
`integrated_commit` persistido, e não libera dependências. Corrija a causa de
ambiente/regressão de forma revisada e solicite `merge` outra vez. O gate detecta
o commit já integrado e revalida; retry de implementação é bloqueado. Não há
rollback destrutivo automático. Revisões novas não são aceitas durante esse
estado, pois a entrega já passou ao gate.

**Snapshot mudou após aprovação.** Não altere o checkout submetido à revisão.
Solicite correção e nova tentativa, que gerará outro snapshot e revisão.

**SQLite ocupado ou indisponível.** Confira permissões e espaço, backup dos
arquivos SQLite/WAL e processos concorrentes. Cada banco é vinculado a um projeto.
Não compartilhe esse banco com o AI Memory. O timeout de contenção é cinco segundos;
falhas não autorizam reserva fora das transações.

**MCP não conecta.** Use caminhos absolutos no registro e confira `claude mcp list`,
daemon em execução, IP/porta do YAML, token privado e aprovações da interface.
O proxy não inicia serviço implicitamente. Campos desconhecidos são recusados.
`pipeline doctor` faz detecção textual do registro; isso não substitui o teste
de conexão no cliente Claude.

**Porta bloqueada pelo sandbox.** Execute o daemon num terminal local autorizado;
o código não tenta contornar permissões. A suíte padrão usa HTTP em memória e
MCP `stdio`, então não precisa de portas. A validação TCP real está no roteiro
opt-in. Não altere `api.host` para expor o serviço na rede.
