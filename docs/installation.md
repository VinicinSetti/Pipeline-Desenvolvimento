# Instalação no macOS Apple Silicon

## Pré-requisitos

Instale Go 1.26 ou superior pelo [site oficial](https://go.dev/dl/) e Git/Xcode
Command Line Tools. Instale [Claude Code](https://code.claude.com/docs/en/setup)
e [Codex CLI](https://developers.openai.com/codex/cli/) seguindo as instruções
atuais de cada fornecedor. Autentique os CLIs interativamente antes de usá-los
no pipeline; o daemon não coleta nem armazena suas credenciais.

Confira `go version`, `git --version`, `claude --version`, `codex --version` e
`codex exec --help`. O driver SQLite utilizado é Go puro; não exige CGO.
Para memória compartilhada, siga [memory.md](memory.md).

## Build e inicialização

```sh
scripts/install.sh --check
scripts/install.sh --build
export PATH="$PWD/bin:$PATH"
```

`--check` apenas identifica plataforma e executáveis; não instala nem modifica
arquivos. `--build` compila dois executáveis e inicializa configuração local
caso não exista. Nenhuma ferramenta de terceiros é instalada, configuração
global alterada ou commit criado. A primeira compilação pode baixar módulos Go.

Para outro projeto, execute `pipeline init` na raiz de um checkout Git que já
tenha commit. Acrescente `.pipeline/` e `pipeline.yaml` ao `.gitignore`; registre
essa mudança manualmente junto das instruções do projeto, mantendo a base limpa.
Não há inicialização Git automática. Este diretório de implementação originalmente
continha apenas o plano, sem `.git`; a criação do histórico fica sob seu controle.

O token é gerado com 32 bytes aleatórios e modo 600. O YAML também é privado.
Defina `validation.commands` para os testes reais do projeto. Em projetos Go,
`init` reconhece `go.mod` e sugere `[go, test, ./...]`. Revise a sugestão.

```sh
pipeline doctor
pipeline start
```

`doctor` reporta ferramentas ausentes com instruções e verifica configuração,
Git, diretórios, token, SQLite existente, registro MCP e conectividade de memória.
Ele pode criar/remover um arquivo temporário nos diretórios para verificar escrita.
O serviço roda em foreground. Fechar Claude não o encerra. Para independência
também do terminal, depois de revisar o YAML:

```sh
nohup pipeline --config /caminho/absoluto/pipeline.yaml start \
  > /caminho/absoluto/.pipeline/server.log 2>&1 &
```

Alternativamente configure um LaunchAgent próprio com caminhos absolutos,
WorkingDirectory do projeto e logs privados. Nenhum serviço de login é instalado
silenciosamente. Encerre o daemon com SIGTERM para cancelar workers e persistir
os resultados antes da saída.

## Claude Code e MCP

Com o daemon em execução:

```sh
claude mcp add --transport stdio --scope local pipeline -- \
  /caminho/para/bin/pipeline --config /caminho/do/projeto/pipeline.yaml mcp
claude mcp list
```

O `--config` absoluto evita depender do diretório de onde Claude inicia o proxy.
A configuração local usa os mecanismos oficiais do Claude. Como alternativa,
mescle manualmente no `.mcp.json` do projeto, sem sobrescrever outros servidores:

```json
{
  "mcpServers": {
    "pipeline": {
      "command": "/caminho/para/bin/pipeline",
      "args": ["--config", "/caminho/do/projeto/pipeline.yaml", "mcp"]
    }
  }
}
```

Aprove a confiança de MCP/hooks na interface oficial dos CLIs. O proxy lê o token
do arquivo local; não é preciso colocá-lo no JSON, em argumentos ou no prompt.
O arquivo não deve ser compartilhado. Não registre o orquestrador como ferramenta
de administração dos workers; Codex recebe apenas a tarefa e o AI Memory.

O SDK MCP fixado em v1.6.0 negocia as versões que suporta, incluindo 2025-11-25.
O pipeline publica 12 ferramentas: as 11 do plano e recuperação explícita de órfãos.
Somente stdout do proxy contém o protocolo; diagnósticos vão para stderr.

Use as instruções de [prompts/orchestrator.md](../prompts/orchestrator.md) na sessão
Claude. O projeto também inclui [CLAUDE.md](../CLAUDE.md) como referência.
