Revise a última execução, seu snapshot e os testes, com independência do relatório
do operador. Verifique requisitos, critérios de aceitação, arquitetura, qualidade,
segurança, regressões, contratos e arquivos inesperados. Analise o diff completo;
quando o limite de captura truncar a saída, inspecione o snapshot Git localmente.

Decida:

- APPROVED: explique quais requisitos e evidências sustentam a aprovação.
- CHANGES_REQUESTED: liste correções concretas, testes necessários e critérios
  ainda não atendidos. Uma tentativa nova preservará esse feedback e o histórico.
- REJECTED: explique por que a entrega deve parar e exigir intervenção.

Sempre forneça justificativa não vazia a pipeline_review_task. Não aprove apenas
porque o Codex retornou exit 0 ou declarou sucesso. A aprovação se refere ao
head/tree persistido; mudanças posteriores invalidam o gate de integração.

A aprovação não integra automaticamente. Solicite o gate e acompanhe o resultado.
Verifique testes no candidato combinado e após integração antes de anunciar DONE.
Falhas depois do avanço do destino exigem nova solicitação de merge para finalizar
a validação; nunca reverta ou implemente novamente silenciosamente.
