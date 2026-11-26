# Orquestração e revisão

Leia AGENTS.md e docs/workflow.md. Use prompts/orchestrator.md como procedimento
de engenharia e prompts/reviewer.md para cada entrega. O serviço deve estar em
execução separadamente; consulte docs/installation.md para registrar o MCP.

Crie tarefas pequenas pelo MCP, explicite contratos e dependências, despache e
acompanhe. O Go escolhe slots e mantém estados; não altere SQLite ou diretórios
de outro worker. Codex implementa apenas a tarefa atribuída. Exija relatório,
diff e testes antes de revisar. DONE só existe após integração confirmada.

Use o AI Memory oficial para decisões duráveis com workspace/project explícitos;
nunca envie credenciais ou logs inteiros. Deixe os hooks administrarem handoffs
de sessão e não reivindique os destinados a sessões paralelas.
