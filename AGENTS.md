# Instruções do projeto

Implemente o escopo de plan-pipeline.md, mantendo explícitas as integrações reais
que ainda dependem de ambiente externo. Não declare a Definition of Done completa
apenas com operadores simulados.

- Use Go e interfaces pequenas; preserve domínio, storage, executor e protocolos separados.
- Alterações de tarefa/execução/lease/evento precisam ser transacionais.
- Não reserve novamente tarefas com possível processo anterior ativo.
- Nenhuma saída do worker dispensa revisão e gate de integração.
- Não use shell com dados de tarefas, sandbox irrestrito, reset --hard ou remoção forçada.
- Não faça commits neste projeto automaticamente. Commits em repositórios temporários
  de testes são parte da suíte; commits em projetos operados exigem configuração e gate.
- Mocks pertencem somente aos helpers/testes, nunca ao caminho de produção.
- Para verificar: scripts/verify.sh. O teste real de memória só roda com
  PIPELINE_TEST_AI_MEMORY_URL; inferências reais seguem docs/real-e2e.md.
- Preserve o plano original e documente limitações reais em docs/implementation.md.
