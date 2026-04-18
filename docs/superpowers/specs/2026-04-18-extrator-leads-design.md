# Extrator de Leads Google Maps — Especificação de Design
**Data:** 2026-04-18  
**Status:** Aprovado  
**Abordagem:** Opção 1 — Todas as melhorias dentro do projeto Go existente

---

## Contexto

O projeto `google-maps-scraper` já funciona como scraper de Google Maps via Playwright. O objetivo é incorporar as ideias de produto do `prospectador-google` (planejamento de nicho brasileiro) e evoluir a ferramenta com:
- UI profissional (dashboard escuro)
- UX de busca mais intuitiva
- Pontuação de completude de dados
- Sistema de qualificação de leads
- Exportação para Google Sheets
- CSV melhorado com colunas em português

**Uso:** pessoal. Sem autenticação complexa, foco em eficiência do usuário.

---

## 1. Interface — Dashboard Escuro

### Layout geral
- **Sidebar esquerda (220px):** formulário de nova busca + histórico de buscas recentes
- **Área principal:** cards de estatísticas no topo + tabela de resultados

### Sidebar
- Logo/título: `🗺 EXTRATOR MAPS`
- Seção "NOVA BUSCA" com campos (ver seção 2)
- Botão `▶ Extrair Leads` (azul, destaque)
- Link colapsável `⚙ Configurações avançadas` (zoom, profundidade, proxies, idioma)
- Seção "BUSCAS RECENTES" com cards compactos mostrando: nome, nº de leads, status (extraindo / concluído), data

### Área principal
**Cards de estatísticas (topo):**
| Card | Cor da borda | Conteúdo |
|------|-------------|---------|
| Total de Leads | azul | número total extraído |
| Premium + Qualificados | verde | leads com score ≥ 60 |
| Básicos | amarelo | leads com score 40–59 |
| Fracos / Sem telefone | vermelho | leads com score < 40 ou sem tel. |

**Barra de ações:** nome da busca, botão `↓ Baixar CSV`, botão `📊 Exportar Google Sheets`, botão `✕ Excluir`

**Tabela de resultados:** Empresa | Endereço | Telefone | Site | Completude | Qualificação

### Paleta de cores (tema escuro)
- Fundo principal: `#0f172a`
- Painéis/cards: `#1e293b`
- Bordas: `#334155`
- Texto principal: `#e2e8f0`
- Texto secundário: `#94a3b8`
- Azul destaque: `#0ea5e9`
- Verde: `#22c55e`
- Amarelo: `#f59e0b`
- Vermelho: `#ef4444`

---

## 2. Formulário de Busca — UX Intuitiva

### Campos principais (sempre visíveis)
| Campo antigo | Campo novo | Comportamento |
|---|---|---|
| "Nome do cargo" | **Nome da busca** | Gerado automaticamente: `pizzaria-sao-paulo`. Editável. |
| Palavras-chave (textarea) | **Tipo de negócio** | Campo de texto simples. Ex: `pizzaria`, `dentista` |
| *(não existia)* | **Cidade / Estado** | Campo de texto. Ex: `São Paulo, SP` |
| Linguagem | Oculta | Fixada em `pt` por padrão nas configurações avançadas |

A keyword enviada ao scraper é montada automaticamente: `{tipo de negócio} em {cidade}`.

### Configurações avançadas (colapsável)
- Zoom do mapa (padrão: 14)
- Profundidade de paginação (padrão: 3)
- Tempo máximo de extração
- Proxies
- Idioma (padrão: pt)
- Extração de emails (checkbox)

---

## 3. Pontuação de Completude

Cada lead recebe um badge de completude baseado nos campos preenchidos:

| Badge | Critério |
|---|---|
| 🟢 **completo** | Tem nome + telefone + endereço + site |
| 🟡 **parcial** | Falta site ou endereço, mas tem telefone |
| 🔴 **sem telefone** | Não tem telefone (campo `Phone` vazio) |

Esta pontuação é calculada no backend Go no momento de gerar a resposta/CSV, sem chamadas adicionais ao Google.

---

## 4. Sistema de Qualificação de Leads (Lead Score)

### Regra de bloqueio (prioridade máxima)
**Se o lead não tiver telefone → classificado como ⚠️ FRACO automaticamente**, independente de qualquer pontuação. Negócio sem telefone não é prospectável por telefone.

### Pontuação (0–100 pts) — apenas para leads com telefone
| Critério | Pontos |
|---|---|
| Mais de 5 fotos (`len(Images) > 5`) | +20 |
| Mais de 20 fotos | +10 extra |
| Avaliação média ≥ 4.0 (`ReviewRating >= 4.0`) | +15 |
| Avaliações recentes ≤ 30 dias (campo `when` dos `UserReviews`) | +15 |
| Comentários com sentimento positivo (palavras-chave: "ótimo", "excelente", "recomendo", "perfeito") | +10 |
| Horários de funcionamento preenchidos (`len(OpenHours) > 0`) | +10 |
| Descrição do negócio preenchida (`Description != ""`) | +5 |
| Popular times disponível (`len(PopularTimes) > 0`) | +5 |
| Tem site (`WebSite != ""`) | +5 |
| Tem telefone (`Phone != ""`) | +5 |

**Total máximo: 100 pts**

### Classificação final
| Classificação | Condição | Badge |
|---|---|---|
| ⚠️ **FRACO** | Sem telefone (regra de bloqueio) OU score < 40 | vermelho |
| 📋 **BÁSICO** | Score 40–59 | azul claro |
| ⭐ **QUALIFICADO** | Score 60–79 | verde |
| 🏆 **PREMIUM** | Score 80–100 | dourado |

### Implementação
- Função `CalculateLeadScore(entry Entry) LeadScore` no pacote `gmaps`
- Struct `LeadScore { Score int; Grade string; Completude string }`
- Chamada no momento de montar a resposta e o CSV

---

## 5. CSV Melhorado

### Colunas em português (principais)
| Coluna CSV | Fonte (`Entry`) |
|---|---|
| Nome | `Title` |
| Categoria | `Category` |
| Telefone | `Phone` |
| Site | `WebSite` |
| Email | `Emails[0]` (se disponível) |
| Endereço | `Address` |
| Cidade | `CompleteAddress.City` |
| Estado | `CompleteAddress.State` |
| CEP | `CompleteAddress.PostalCode` |
| Avaliação | `ReviewRating` |
| Nº de Avaliações | `ReviewCount` |
| Nº de Fotos | `len(Images)` |
| Horário de Funcionamento | `OpenHours` (formatado) |
| Status do Negócio | `Status` |
| Completude | `LeadScore.Completude` |
| Qualificação | `LeadScore.Grade` |
| Pontuação | `LeadScore.Score` |
| Link Google Maps | `Link` |

Colunas técnicas (`cid`, `data_id`, `place_id`, `plus_code`, `popular_times`, `reviews_per_rating`, `reservations`, `order_online`) movidas para um segundo arquivo CSV opcional `*_completo.csv`.

---

## 6. Exportação para Google Sheets

### Fluxo
1. Usuário clica em `📊 Exportar Google Sheets`
2. Modal abre pedindo o **ID da planilha** (ex: `1BxiMVs0XRA5nFMdKvBdBZjgmUUqptlbs74OgVE2upms`)
3. Backend autentica via **Service Account** (arquivo `credentials.json` na raiz do projeto)
4. Dados exportados em lote (`batchUpdate`) — uma aba por busca, nomeada com o nome da busca
5. Colunas idênticas ao CSV melhorado
6. Confirmação visual na UI após exportação

### Configuração inicial
- Arquivo `credentials.json` (Google Service Account) na raiz do projeto
- Variável de ambiente `GOOGLE_CREDENTIALS_FILE=./credentials.json`
- Instrução no README sobre como criar a Service Account e compartilhar a planilha

### Dependência Go
`google.golang.org/api/sheets/v4` e `google.golang.org/api/option`

---

## 7. Arquivos a modificar / criar

| Arquivo | Ação | Motivo |
|---|---|---|
| `web/static/templates/index.html` | Reescrever | Nova UI dark dashboard |
| `web/static/css/main.css` | Reescrever | Estilos dark theme |
| `web/web.go` | Editar | Novos handlers (sheets export) |
| `web/service.go` | Editar | Lógica de keyword composta nicho+cidade |
| `gmaps/entry.go` | Editar | Adicionar `LeadScore`, `CalculateLeadScore()`, CSV melhorado |
| `gmaps/score.go` | Criar | Função de pontuação isolada |
| `sheets/sheets.go` | Criar | Integração com Google Sheets API |
| `web/static/templates/job_row.html` | Editar | Mostrar score e completude |

---

## 8. O que NÃO muda

- Backend de scraping (Playwright, gmaps jobs, scraper) — não tocar
- Modo CLI e AWS Lambda — não tocar
- Admin dashboard — não tocar
- Banco de dados SQLite — não tocar
- API REST v1 — não tocar

---

## Critérios de sucesso

- [ ] UI dark dashboard funcional em `localhost:8080`
- [ ] Busca com campos "Tipo de negócio" + "Cidade/Estado" gerando keyword correta
- [ ] "Nome da busca" gerado automaticamente e editável
- [ ] Badge de completude visível na tabela (completo / parcial / sem telefone)
- [ ] Lead score calculado e exibido em todas as linhas da tabela
- [ ] Leads sem telefone sempre marcados como FRACO
- [ ] CSV exportado com colunas em português
- [ ] Botão Google Sheets funcionando com `credentials.json`
