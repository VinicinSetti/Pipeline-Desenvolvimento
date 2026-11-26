# Multi-Agent Development Pipeline

**Português** | [English](README.en.md)

Orquestrador local em Go para Claude Code planejar e revisar tarefas executadas
por até três Codex em Git Worktrees. SQLite mantém a fila e os leases; AI Memory
fornece o contexto compartilhado por sua interface MCP oficial.

O serviço é independente da sessão do Claude. Entregas ficam em `REVIEW` até
revisão explícita; `DONE` exige integração confirmada e testes aprovados.

## Começar

Requisitos: Go 1.26+, Git, Claude Code e Codex autenticados. O alvo principal é
macOS Apple Silicon. AI Memory é opcional por padrão e necessário para validar o
fluxo completo de memória. Consulte [instalação](docs/installation.md).

```sh
scripts/install.sh --check
scripts/install.sh --build
export PATH="$PWD/bin:$PATH"
```

Em um projeto Git que já tenha commit inicial:

```sh
pipeline init
# Ignore .pipeline/ e pipeline.yaml; preserve/registre alterações existentes.
# Configure validation.commands e o escopo do AI Memory em pipeline.yaml.
pipeline doctor
pipeline start
```

Execute `start` em um terminal dedicado. Para manter o processo após fechar o
terminal, use seu gerenciador de serviços ou `nohup`; veja a documentação.
Inicializar o pipeline não cria repositório Git nem commits no projeto.

Registre no Claude Code o proxy MCP com caminhos absolutos:

```sh
claude mcp add --transport stdio --scope local pipeline -- \
  /caminho/para/bin/pipeline --config /caminho/do/projeto/pipeline.yaml mcp
```

Use [o prompt do orquestrador](prompts/orchestrator.md) no Claude. A configuração
`execution.allow_commits: true` autoriza a criação de commits **somente quando
uma integração aprovada for solicitada**. Seu padrão é `false`.

```sh
pipeline status
pipeline tasks --status REVIEW
pipeline workers
pipeline task show TASK-ID
pipeline logs TASK-ID
pipeline help
```

## Verificação

```sh
scripts/verify.sh
```

A suíte usa repositórios temporários e operadores simulados. Ela exercita SQLite
concorrente, prioridades, dependências, três workers, revisão, retry, integração,
conflitos, cancelamento, timeout, JSON inválido, recuperação, API e MCP `stdio`.
Nenhum serviço de IA é chamado por padrão.

O código foi compilado e os testes com `-race` passaram no macOS ARM64. A suíte
de API usa transporte HTTP em memória, pois o sandbox deste ambiente impede
`listen` em portas locais. Claude/Codex com inferência real e AI Memory instalado
**ainda precisam de validação externa**; o [roteiro real](docs/real-e2e.md) registra
autenticação, permissões, possíveis custos e critérios de aceite. Não se considera
cumprida a Definition of Done completa do plano antes dessa validação.

## Documentação

- [Arquitetura, persistência e garantias](docs/architecture.md)
- [Instalação no macOS ARM64 e MCP](docs/installation.md)
- [Configuração YAML](docs/configuration.md)
- [Fluxo de tarefas e revisão](docs/workflow.md)
- [AI Memory, hooks e handoffs](docs/memory.md)
- [Diagnóstico e recuperação](docs/troubleshooting.md)
- [Estado das fases e evidências](docs/implementation.md)
- [Teste com CLIs reais](docs/real-e2e.md)

As interfaces externas verificadas estão em [fontes e versões](docs/sources.md).
