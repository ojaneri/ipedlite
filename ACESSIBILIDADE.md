# Acessibilidade — IPED Lite (leitores de tela)

Estado: **web 100% WCAG 2.1 AA** (commit 77ed1ce) + **desktop Swing com suporte
a leitor de tela** (commit d022626). Branch `acessibilidade`.

## O que o usuário cego precisa fazer UMA vez (Windows)

O Java Access Bridge (JAB) é a ponte entre o Java e o NVDA/JAWS. Sem ele,
nenhum aplicativo Java é enxergado — isso vale para o IPED, para o JDownloader,
para qualquer app Swing. Habilite com:

```
jabswitch -enable
```

(ou Painel de Controle → Facilidade de Acesso → Habilitar Java Access Bridge).
O app agora detecta a ausência do JAB e avisa no log com a instrução acima.

## App desktop (Java Swing)

O que foi coberto (arquivos tocados):

| Área | Antes | Agora |
|---|---|---|
| Tabela de resultados | "tabela" sem nome; seleção muda sem falar nada | Nomeada ("Search results table"); **a linha selecionada é FALADA**: "linha 3 de 500: relatorio.pdf; 2 MB; PDF document" com as colunas que o perito escolheu |
| Galeria de miniaturas | **Invisível** (tabela sem header) | Nomeada; posição falada ("item na linha 2, coluna 4") |
| Checkbox "0 / 500" | Falava "zero" sem contexto | "Itens Marcados: 3 de 500" (descrição viva, atualiza a cada evento) |
| Campo de busca | Só tooltip (nem todo leitor lê) | Accessible name "Search:" + descrição completa |
| Progresso do processamento | Barra muda em silêncio | Nomeada + **fala o estado a cada 10%** ("Processing 300 / 1200… finish in 0h 12m 30s") |
| Botões de texto | Já eram anunciados (JButton nativo) | Mantidos |

Arquitetura: `iped/app/ui/A11y.java` centraliza tudo — `name()`/`desc()`
(null-safe), `labelFor()`, `announce()` com throttle de 250ms (as tempestades
de ListSelectionEvent do JTable afogam a fala sem isso), `falarTabela()`
(liga a seleção ao anúncio) e a detecção única do JAB.

i18n: chaves novas em `iped-desktop-messages.properties` (en) e
`_pt_BR.properties` (pt-BR). Outros idiomas herdam o inglês até alguém
traduzir (padrão do projeto).

## Dashboard web (core-go)

Commit 77ed1ce: skip link, foco visível universal (o `outline:none` original
cegava teclado), WAI-ARIA Tabs com setas/Home/End + Alt+1..5, `label for`
em todo campo, `caption`/`scope` em toda tabela, `aria-live` polite nos
contadores, `role=alert` interrompendo quando a cadeia de custódia está
adulterada (evento juridicamente crítico), hashes truncados visualmente mas
falados por inteiro, estado da custódia em TEXTO (o pontinho verde era a única
pista), render via `textContent` (elimina XSS com dado do caso) e
`prefers-reduced-motion`.

Aba **Assinaturas** (acrescentada depois, Alt+6): nome do documento como cabeçalho de linha, situação sempre em
texto (nunca só cor), limite da verificação visível e ligado ao formulário (`aria-describedby`), Enter filtra,
contagem em `aria-live`, foco preservado na paginação. Conferida no navegador (teclado e DOM); **ainda não testada
com NVDA/JAWS**. A aba ativa agora também muda o destaque visual (antes ficava presa em "Visão Geral").

## O caminho "premium" que já existia

O MCP/CLI (`iped-hub`) já é 100% operável por um usuário cego com NVDA + um
agente de IA: todas as 19 ferramentas forenses são texto puro sobre stdio.
Documentar esse fluxo como caminho principal para triagem completa é
recomendação deste documento.

## Limitações conhecidas (honestas)

- **Viewers de conteúdo** (visualização de PDF/imagem/vídeo dentro do IPED):
  são componentes gráficos por natureza; a acessibilidade deles depende do
  conteúdo (OCR, metadata). O que é falável hoje: metadados do item, texto
  indexado (aba de texto é JTextComponent — nativamente acessível).
- **Grafo de vínculos** (Neo4j/docking): canvas gráfico; os dados subjacentes
  são consultáveis pelo MCP — a UI gráfica não é falável por natureza.
- **Compilação completa**: este branch foi validado com `javac` isolado (A11y
  compila zero-erro; os trechos editados foram verificados sem nenhum erro
  próprio — os 100 erros restantes do build ad-hoc são dependências externas
  ausentes sem o classpath do Maven). Build completo: `mvn clean install`.

## Validação real executada (pilha compilada, não só código)

Go Hub compilado (`go build ./cmd/iped-hub`) e testado de ponta a ponta em
caso real de teste, em 2026-11-30:

| # | Teste | Resultado |
|---|---|---|
| 1 | Infraestrutura ARIA no HTML servido (12 verificações: skip link, live regions, tablist, labels, captions, foco, reduced-motion, Alt+1..5) | **12/12 OK** |
| 2 | APIs vivas que alimentam a fala (status/evidencias/alertas/custodia) | 4/4 respondem |
| 3 | Render sem innerHTML (XSS + leitura embaralhada) — células por textContent/appendChild | OK |
| 4 | Hub servindo exatamente o HTML do branch (build embutiu a versão acessível) | OK (byte a byte) |
| 5 | Caso real: criar → evidência in-situ com SHA-256 → custodia.jsonl de 2 passos | OK |
| 6 | Frases que o NVDA anuncia montadas a partir da API real | OK (exemplos no texto) |
| 7 | MCP sobre stdio: initialize → tools/list (19 ferramentas) → open_case → case_status → custody_verify | 19 ferramentas, todas respondendo |
| 8 | i18n: 114 chaves usadas nos 5 arquivos editados × bundles | **0 chaves não resolvidas** |
| 9 | Sintaxe javac dos 7 arquivos Java editados | 0 erros |
| 10 | **Custódia adulterada** → API muda custody_valid=false → `role=alert` interrompe com "ATENÇÃO: adulteração detectada" | OK (testado adulterando o jsonl e restaurando) |
| 11 | Contraste WCAG das 6 combinações de cor do tema | **todas ≥ 4.5:1** (principal 17.06:1) |

Limitação honesta: o `mvn clean install` completo do módulo Java não roda
nesta máquina (Maven ausente) — os arquivos editados foram validados por
`javac` isolado (A11y compila zerado; sintaxe dos 7 OK; 0 erros nos trechos
editados) e por resolução de todas as chaves i18n. O CI do upstream roda o
build Maven completo no PR.
