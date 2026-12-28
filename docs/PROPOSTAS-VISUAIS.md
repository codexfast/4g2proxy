# Propostas visuais — APK e painel

**Estado: primeira rodada rejeitada pelo operador.** Não implementadas no app nem no painel.

## Revisão: componentes existentes — aprovada e implementada

A nova prévia está em [`proposta-componentes.html`](proposta-componentes.html).

- **Painel:** Tabler 1.0, baseado em Bootstrap 5.3. Tabela, navegação por abas,
  formulários e modais padrão da biblioteca. Sem cartões de métricas.
- **Android:** Material Design 3, demonstrado com componentes reais MDUI 2.1.4
  na prévia web. Campos, abas, switches, listas e botões da biblioteca.
- **Implementação Android:** Material Components para Android com Gradle,
  sem MDUI/WebView no APK. Abas Status, Conexão e Ajustes.
- A prévia carrega bibliotecas via CDN e usa somente dados fictícios. A produção
  distribui os assets web localmente, embutidos no binário Go.
- A logo original de quatro barras foi preservada: azul Tabler no painel e
  roxo Material no APK. O pacote Android e as preferências foram mantidos.
- Salvar alterações com o agente ativo pede confirmação e para o serviço.
  O operador toca em Iniciar para aplicar; não há reinício automático.

### Primeira rodada (histórico)

Abra [`propostas-visuais.html`](propostas-visuais.html) no navegador.
O protótipo é independente, usa dados fictícios e não acessa servidor algum.
Permite comparar três direções, buscar dispositivos de exemplo, selecionar
linhas nas opções 2/3 e alternar operação/configuração do app.

## 1. Claro essencial

- Branco e cinza-azulado, ação principal azul e estados com texto e cor.
- Painel em cartões, IP de saída em destaque e credenciais sob demanda.
- APK com operação em primeiro plano e configuração separada.
- Melhor para poucos dispositivos e uso eventual.
- Limite: cartões exigem mais rolagem em frotas maiores.

## 2. Escuro operacional — recomendada

- Grafite, superfícies discretas e verde suave para ação/estado ativo.
- Lista de dispositivos com detalhes do selecionado.
- Copiar proxy como ação frequente; QR e troca de IP como ações secundárias.
- APK com operação, configuração e diagnóstico claramente separados.
- Melhor equilíbrio entre apresentação e operação diária.
- Exige controlar seleção no frontend, mas não depende de novos endpoints.

## 3. Compacto técnico

- Paleta mineral, verde fechado, bordas discretas e dados monoespaçados.
- Tabela compacta com portas, IPs e diagnóstico próximo dos detalhes.
- APK mais direto, com separadores e campos técnicos agrupados.
- Melhor para leitura frequente de muitos dispositivos.
- Precisa adaptar a tabela em telas pequenas e preservar alvos de toque.

## Mudanças comuns propostas

1. Identidade visual compartilhada entre APK e painel.
2. Hierarquia de texto, espaçamento consistente e estados de foco acessíveis.
3. No APK, separar operação de configuração; destacar leitura de QR.
4. Agrupar TLS, fingerprint e credenciais em configuração avançada.
5. No painel, ocultar senha por padrão e manter copiar/revelar nos detalhes.
6. Remover fica no menu secundário, com a confirmação já existente.
7. Busca local por nome, resumo online/total e soma dos contadores disponíveis.
8. Logs detalhados fora do caminho principal; falha de atualização visível.

## Escopo e fidelidade dos dados

- Não apresentar `AgentService.RUNNING` como confirmação de túnel conectado.
  O app atual sabe se o serviço está ativo e mostra a última linha do agente.
- Os contadores do painel não são uma série temporal: não prometer gráficos
  de tráfego diário, histórico ou latência sem implementar coleta própria.
- IP de saída está disponível no painel; não presumir essa informação no APK.
- Root não é telemetria hoje disponível no status do painel. A interface deve
  explicar o requisito e mostrar o resultado real do comando, sem inventar
  um indicador de capacidade.
- Não incluir automação de rotação nem novos comandos remotos neste redesign.
- Os controles do protótipo simulam navegação e feedback; não são integração.
- O esforço relativo das três opções é médio: maior no layout Android, menor
  na estilização web. A implementação pode manter Java nativo e HTML/CSS/JS
  embutidos, sem introduzir framework.

## Depois da escolha

Implementar somente a direção aprovada. Validar telas vazias, offline,
iniciando, serviço ativo, erro de atualização, permissões e Wi-Fi ativo.
Verificar leitura em tela pequena, teclado, contraste e comportamento do QR.

O README descreve o funcionamento atual; as telas propostas só devem ser
apresentadas como produto disponível depois de implementadas e verificadas.
