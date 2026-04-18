# Extrator de Leads Google Maps — Plano de Implementação

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Transformar o google-maps-scraper em um extrator de leads profissional com dashboard escuro, busca por nicho+cidade, pontuação de qualificação de leads, CSV melhorado em português e exportação para Google Sheets.

**Architecture:** Todas as mudanças ficam dentro do projeto Go existente. O backend de scraping (Playwright, gmaps jobs, runner) não é tocado. A lógica de score é adicionada ao pacote `gmaps`. A UI é reescrita com HTML/CSS puro + HTMX. O pacote `sheets` é criado para a integração com Google Sheets API.

**Tech Stack:** Go 1.26, HTMX 1.9, CSS puro (dark theme), Google Sheets API v4 (`google.golang.org/api/sheets/v4`)

---

## Mapa de Arquivos

| Arquivo | Ação | Responsabilidade |
|---|---|---|
| `gmaps/score.go` | Criar | LeadScore, Completude, Grade, CalculateLeadScore() |
| `gmaps/score_test.go` | Criar | Testes unitários do sistema de pontuação |
| `gmaps/entry.go` | Modificar | CsvHeaders() e CsvRow() com colunas em português |
| `web/web.go` | Modificar | formData com nicho+cidade, handler scrape, handlers sheets/stats |
| `sheets/sheets.go` | Criar | Função ExportCSVToSheet via Service Account |
| `web/static/css/main.css` | Reescrever | Dark theme completo |
| `web/static/templates/index.html` | Reescrever | Dashboard escuro com sidebar |
| `web/static/templates/job_row.html` | Reescrever | Card de job na sidebar |
| `web/static/templates/job_rows.html` | Reescrever | Lista de cards de jobs |

---

## Task 1: Sistema de Lead Score

**Files:**
- Create: `gmaps/score.go`
- Create: `gmaps/score_test.go`

- [ ] **Step 1: Criar gmaps/score.go**

```go
package gmaps

import "strings"

// Completude descreve o nível de preenchimento dos dados de contato do lead.
type Completude string

const (
	CompletudeFull    Completude = "completo"
	CompletudeParcial Completude = "parcial"
	CompletudeNoPhone Completude = "sem telefone"
)

// Grade é a classificação final de qualificação do lead.
type Grade string

const (
	GradePremium    Grade = "PREMIUM"
	GradeQualified  Grade = "QUALIFICADO"
	GradeBasic      Grade = "BÁSICO"
	GradeWeak       Grade = "FRACO"
)

// LeadScore agrega completude e pontuação de qualificação de um lead.
type LeadScore struct {
	Score      int
	Grade      Grade
	Completude Completude
}

// CalculateLeadScore calcula o LeadScore de um Entry.
// Regra de bloqueio: se Phone estiver vazio, Grade é sempre GradeWeak
// independente de qualquer outra pontuação.
func CalculateLeadScore(e *Entry) LeadScore {
	ls := LeadScore{}

	// Regra de bloqueio: sem telefone = FRACO forçado
	if e.Phone == "" {
		ls.Completude = CompletudeNoPhone
		ls.Grade = GradeWeak
		ls.Score = 0
		return ls
	}

	// Completude
	if e.WebSite != "" && e.Address != "" {
		ls.Completude = CompletudeFull
	} else {
		ls.Completude = CompletudeParcial
	}

	score := 0

	// Fotos (max +30)
	if len(e.Images) > 5 {
		score += 20
		if len(e.Images) > 20 {
			score += 10
		}
	}

	// Avaliação (max +15)
	if e.ReviewRating >= 4.0 {
		score += 15
	}

	// Avaliações recentes (max +15)
	if hasRecentReviews(e.UserReviews) {
		score += 15
	}

	// Sentimento positivo nos comentários (max +10)
	if hasPositiveSentiment(e.UserReviews) {
		score += 10
	}

	// Horários preenchidos (max +10)
	if len(e.OpenHours) > 0 {
		score += 10
	}

	// Descrição do negócio (max +5)
	if e.Description != "" {
		score += 5
	}

	// Popular times disponível (max +5)
	if len(e.PopularTimes) > 0 {
		score += 5
	}

	// Tem site (max +5)
	if e.WebSite != "" {
		score += 5
	}

	// Tem telefone — já confirmado acima (max +5)
	score += 5

	if score > 100 {
		score = 100
	}

	ls.Score = score

	switch {
	case score >= 80:
		ls.Grade = GradePremium
	case score >= 60:
		ls.Grade = GradeQualified
	case score >= 40:
		ls.Grade = GradeBasic
	default:
		ls.Grade = GradeWeak
	}

	return ls
}

// hasRecentReviews retorna true se alguma avaliação foi feita recentemente (~30 dias).
// Usa o campo When que é uma string relativa como "há 2 dias", "há 1 semana".
func hasRecentReviews(reviews []Review) bool {
	recentIndicators := []string{
		"hora", "horas", "dia", "dias", "semana", "semanas",
		"hour", "hours", "day", "days", "week", "weeks",
	}

	for _, r := range reviews {
		when := strings.ToLower(r.When)
		for _, indicator := range recentIndicators {
			if strings.Contains(when, indicator) {
				return true
			}
		}
	}

	return false
}

// hasPositiveSentiment retorna true se pelo menos 2 avaliações contêm palavras positivas.
func hasPositiveSentiment(reviews []Review) bool {
	positiveWords := []string{
		"ótimo", "excelente", "recomendo", "perfeito", "maravilhoso",
		"incrível", "fantástico", "top", "parabéns", "amei",
		"great", "excellent", "perfect", "amazing", "wonderful",
		"recommend", "fantastic", "love", "best",
	}

	count := 0

	for _, r := range reviews {
		desc := strings.ToLower(r.Description)
		for _, word := range positiveWords {
			if strings.Contains(desc, word) {
				count++
				break
			}
		}

		if count >= 2 {
			return true
		}
	}

	return false
}
```

- [ ] **Step 2: Criar gmaps/score_test.go**

```go
package gmaps_test

import (
	"testing"

	"github.com/gosom/google-maps-scraper/gmaps"
	"github.com/stretchr/testify/require"
)

func TestCalculateLeadScore_SemTelefone_EhSempreFraco(t *testing.T) {
	e := &gmaps.Entry{
		Title:        "Empresa Sem Telefone",
		Phone:        "",
		ReviewRating: 4.9,
		Images:       make([]gmaps.Image, 25),
		WebSite:      "https://example.com",
		Address:      "Rua Principal, 1",
	}

	ls := gmaps.CalculateLeadScore(e)

	require.Equal(t, gmaps.GradeWeak, ls.Grade, "sem telefone deve ser sempre FRACO")
	require.Equal(t, gmaps.CompletudeNoPhone, ls.Completude)
	require.Equal(t, 0, ls.Score, "sem telefone score deve ser 0")
}

func TestCalculateLeadScore_Premium(t *testing.T) {
	e := &gmaps.Entry{
		Phone:        "(11) 9999-8888",
		WebSite:      "https://example.com.br",
		Address:      "Rua das Flores, 123",
		ReviewRating: 4.8,
		ReviewCount:  200,
		Images:       make([]gmaps.Image, 25),
		OpenHours:    map[string][]string{"Monday": {"09:00-18:00"}},
		Description:  "Excelente restaurante no centro",
		PopularTimes: map[string]map[int]int{"Monday": {12: 80}},
		UserReviews: []gmaps.Review{
			{Description: "lugar excelente, recomendo muito!", When: "há 2 dias"},
			{Description: "ótimo atendimento, perfeito!", When: "há 1 semana"},
		},
	}

	ls := gmaps.CalculateLeadScore(e)

	require.Equal(t, gmaps.GradePremium, ls.Grade)
	require.GreaterOrEqual(t, ls.Score, 80)
	require.Equal(t, gmaps.CompletudeFull, ls.Completude)
}

func TestCalculateLeadScore_Qualificado(t *testing.T) {
	e := &gmaps.Entry{
		Phone:        "(11) 3333-4444",
		WebSite:      "https://example.com",
		Address:      "Av. Principal, 1",
		ReviewRating: 4.2,
		Images:       make([]gmaps.Image, 8),
		OpenHours:    map[string][]string{"Monday": {"09:00-18:00"}},
		UserReviews: []gmaps.Review{
			{Description: "muito bom atendimento!", When: "há 3 dias"},
			{Description: "recomendo bastante!", When: "há 1 semana"},
		},
	}

	ls := gmaps.CalculateLeadScore(e)

	require.Equal(t, gmaps.CompletudeFull, ls.Completude)
	require.GreaterOrEqual(t, ls.Score, 60)
	require.Less(t, ls.Score, 80)
	require.Equal(t, gmaps.GradeQualified, ls.Grade)
}

func TestCalculateLeadScore_Fraco_PontuacaoBaixa(t *testing.T) {
	e := &gmaps.Entry{
		Phone:        "(11) 1111-2222",
		ReviewRating: 3.0,
	}

	ls := gmaps.CalculateLeadScore(e)

	require.Equal(t, gmaps.GradeWeak, ls.Grade)
	require.Less(t, ls.Score, 40)
	require.Equal(t, gmaps.CompletudeParcial, ls.Completude)
}

func TestCalculateLeadScore_Basico(t *testing.T) {
	e := &gmaps.Entry{
		Phone:        "(21) 5555-6666",
		Address:      "Rua B, 200",
		ReviewRating: 4.1,
		OpenHours:    map[string][]string{"Tuesday": {"10:00-19:00"}},
	}

	ls := gmaps.CalculateLeadScore(e)

	require.GreaterOrEqual(t, ls.Score, 40)
	require.Less(t, ls.Score, 60)
	require.Equal(t, gmaps.GradeBasic, ls.Grade)
}

func TestCalculateLeadScore_CompletudeCompleto(t *testing.T) {
	e := &gmaps.Entry{
		Phone:   "(11) 1234-5678",
		WebSite: "https://site.com",
		Address: "Rua Teste, 10",
	}

	ls := gmaps.CalculateLeadScore(e)

	require.Equal(t, gmaps.CompletudeFull, ls.Completude)
}

func TestCalculateLeadScore_CompletudeParcial(t *testing.T) {
	e := &gmaps.Entry{
		Phone:   "(11) 1234-5678",
		WebSite: "", // sem site
		Address: "Rua Teste, 10",
	}

	ls := gmaps.CalculateLeadScore(e)

	require.Equal(t, gmaps.CompletudeParcial, ls.Completude)
}
```

- [ ] **Step 3: Rodar os testes para verificar que passam**

```bash
cd "C:\dev\Soluções\Extrator Google maps\google-maps-scraper"
go test ./gmaps/... -run TestCalculateLeadScore -v
```

Esperado: todos os 7 testes PASS.

- [ ] **Step 4: Commit**

```bash
git add gmaps/score.go gmaps/score_test.go
git commit -m "feat(gmaps): add LeadScore system with completude and grade classification"
```

---

## Task 2: CSV em Português com Lead Score

**Files:**
- Modify: `gmaps/entry.go` (funções `CsvHeaders` e `CsvRow`, linhas 159–235)

- [ ] **Step 1: Substituir CsvHeaders() em gmaps/entry.go**

Localizar a função `CsvHeaders()` (linha ~159) e substituir pelo novo conteúdo:

```go
func (e *Entry) CsvHeaders() []string {
	return []string{
		"Nome",
		"Categoria",
		"Telefone",
		"Site",
		"Email",
		"Endereço",
		"Cidade",
		"Estado",
		"CEP",
		"Avaliação",
		"Nº de Avaliações",
		"Nº de Fotos",
		"Horário de Funcionamento",
		"Status do Negócio",
		"Completude",
		"Qualificação",
		"Pontuação",
		"Link Google Maps",
	}
}
```

- [ ] **Step 2: Substituir CsvRow() em gmaps/entry.go**

Localizar a função `CsvRow()` (linha ~198) e substituir pelo novo conteúdo. A função agora chama `CalculateLeadScore` internamente:

```go
func (e *Entry) CsvRow() []string {
	ls := CalculateLeadScore(e)

	email := ""
	if len(e.Emails) > 0 {
		email = e.Emails[0]
	}

	hours := ""
	if len(e.OpenHours) > 0 {
		parts := make([]string, 0, len(e.OpenHours))
		for day, h := range e.OpenHours {
			parts = append(parts, day+": "+strings.Join(h, ", "))
		}
		hours = strings.Join(parts, " | ")
	}

	return []string{
		e.Title,
		e.Category,
		e.Phone,
		e.WebSite,
		email,
		e.Address,
		e.CompleteAddress.City,
		e.CompleteAddress.State,
		e.CompleteAddress.PostalCode,
		stringify(e.ReviewRating),
		stringify(e.ReviewCount),
		stringify(len(e.Images)),
		hours,
		e.Status,
		string(ls.Completude),
		string(ls.Grade),
		stringify(ls.Score),
		e.Link,
	}
}
```

- [ ] **Step 3: Build para verificar que compila sem erros**

```bash
cd "C:\dev\Soluções\Extrator Google maps\google-maps-scraper"
go build ./...
```

Esperado: nenhum erro.

- [ ] **Step 4: Rodar os testes do pacote gmaps**

```bash
go test ./gmaps/... -v
```

Esperado: todos os testes PASS (nenhum deve quebrar com a mudança de CSV).

- [ ] **Step 5: Commit**

```bash
git add gmaps/entry.go
git commit -m "feat(gmaps): rewrite CSV to Portuguese columns with lead score"
```

---

## Task 3: Formulário de Busca — Nicho + Cidade

**Files:**
- Modify: `web/web.go`

**Mudanças:** 
1. Adicionar `Nicho` e `Cidade` ao struct `formData`
2. Adicionar função helper `slugify()`
3. Atualizar handler `scrape` para ler `nicho`+`cidade` e compor keyword
4. Atualizar handler `index` com valores padrão

- [ ] **Step 1: Atualizar struct formData em web/web.go**

Localizar o struct `formData` (linha ~167) e substituir:

```go
type formData struct {
	Name     string
	Nicho    string
	Cidade   string
	MaxTime  string
	Keywords []string
	Language string
	Zoom     int
	FastMode bool
	Radius   int
	Lat      string
	Lon      string
	Depth    int
	Email    bool
	Proxies  []string
}
```

- [ ] **Step 2: Adicionar função slugify após o struct formData**

Adicionar logo após o struct `formData` (após o método `ProxiesString`, linha ~213):

```go
// slugify converte uma string em slug para nome de busca.
// Ex: "São Paulo, SP" → "sao-paulo-sp"
func slugify(s string) string {
	replacer := strings.NewReplacer(
		"ã", "a", "â", "a", "á", "a", "à", "a",
		"ê", "e", "é", "e", "è", "e",
		"î", "i", "í", "i",
		"õ", "o", "ô", "o", "ó", "o",
		"û", "u", "ú", "u", "ü", "u",
		"ç", "c",
		"Ã", "a", "Â", "a", "Á", "a",
		"Ê", "e", "É", "e",
		"Î", "i", "Í", "i",
		"Õ", "o", "Ô", "o", "Ó", "o",
		"Û", "u", "Ú", "u",
		"Ç", "c",
		",", "", ".", "", "/", "-", " ", "-",
	)
	s = replacer.Replace(strings.ToLower(s))
	// colapsar múltiplos hífens
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return strings.Trim(s, "-")
}
```

- [ ] **Step 3: Atualizar o handler index() com defaults**

Localizar o handler `index` e atualizar o `data` (linha ~230):

```go
data := formData{
	Name:     "",
	Nicho:    "",
	Cidade:   "",
	MaxTime:  "10m",
	Keywords: []string{},
	Language: "pt",
	Zoom:     15,
	FastMode: false,
	Radius:   10000,
	Lat:      "0",
	Lon:      "0",
	Depth:    10,
	Email:    false,
}
```

- [ ] **Step 4: Atualizar o handler scrape() para ler nicho+cidade**

Localizar o handler `scrape` (linha ~247). Substituir o bloco que lê `keywords` e `name` (linhas ~261–301) pelo novo código:

```go
newJob := Job{
    ID:     uuid.New().String(),
    Date:   time.Now().UTC(),
    Status: StatusPending,
    Data:   JobData{},
}

maxTimeStr := r.Form.Get("maxtime")
maxTime, err := time.ParseDuration(maxTimeStr)
if err != nil {
    http.Error(w, "tempo máximo inválido", http.StatusUnprocessableEntity)
    return
}
if maxTime < time.Minute*3 {
    http.Error(w, "tempo máximo deve ser maior que 3m", http.StatusUnprocessableEntity)
    return
}
newJob.Data.MaxTime = maxTime

nicho := strings.TrimSpace(r.Form.Get("nicho"))
cidade := strings.TrimSpace(r.Form.Get("cidade"))

if nicho == "" || cidade == "" {
    http.Error(w, "tipo de negócio e cidade são obrigatórios", http.StatusUnprocessableEntity)
    return
}

// compõe a keyword para o scraper
keyword := nicho + " em " + cidade
newJob.Data.Keywords = []string{keyword}

// nome gerado automaticamente se não fornecido
name := strings.TrimSpace(r.Form.Get("name"))
if name == "" {
    name = slugify(nicho) + "-" + slugify(cidade)
}
newJob.Name = name

newJob.Data.Lang = r.Form.Get("lang")
if newJob.Data.Lang == "" {
    newJob.Data.Lang = "pt"
}

newJob.Data.Zoom, err = strconv.Atoi(r.Form.Get("zoom"))
if err != nil {
    newJob.Data.Zoom = 15
}

if r.Form.Get("fastmode") == "on" {
    newJob.Data.FastMode = true
}

newJob.Data.Radius, err = strconv.Atoi(r.Form.Get("radius"))
if err != nil {
    newJob.Data.Radius = 10000
}

newJob.Data.Lat = r.Form.Get("latitude")
newJob.Data.Lon = r.Form.Get("longitude")

newJob.Data.Depth, err = strconv.Atoi(r.Form.Get("depth"))
if err != nil {
    newJob.Data.Depth = 10
}

newJob.Data.Email = r.Form.Get("email") == "on"

proxies := strings.Split(r.Form.Get("proxies"), "\n")
for _, p := range proxies {
    p = strings.TrimSpace(p)
    if p != "" {
        newJob.Data.Proxies = append(newJob.Data.Proxies, p)
    }
}
```

- [ ] **Step 5: Build para verificar que compila**

```bash
go build ./...
```

Esperado: nenhum erro.

- [ ] **Step 6: Commit**

```bash
git add web/web.go
git commit -m "feat(web): replace keywords textarea with nicho+cidade fields, auto-generate job name"
```

---

## Task 4: Pacote Google Sheets

**Files:**
- Create: `sheets/sheets.go`

- [ ] **Step 1: Instalar dependências**

```bash
cd "C:\dev\Soluções\Extrator Google maps\google-maps-scraper"
go get google.golang.org/api/sheets/v4
go get google.golang.org/api/option
```

Esperado: `go.mod` e `go.sum` atualizados sem erros.

- [ ] **Step 2: Criar diretório sheets/**

```bash
mkdir sheets
```

- [ ] **Step 3: Criar sheets/sheets.go**

```go
package sheets

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"

	"google.golang.org/api/option"
	googlesheets "google.golang.org/api/sheets/v4"
)

// ExportCSVToSheet lê o CSV em csvPath e exporta todas as linhas para uma nova aba
// (nomeada sheetName) na planilha identificada por spreadsheetID.
// credFile é o caminho para o arquivo JSON de Service Account do Google.
func ExportCSVToSheet(ctx context.Context, credFile, spreadsheetID, sheetName, csvPath string) error {
	srv, err := googlesheets.NewService(ctx, option.WithCredentialsFile(credFile))
	if err != nil {
		return fmt.Errorf("criando serviço Sheets: %w", err)
	}

	// Abrir e ler o CSV
	f, err := os.Open(csvPath)
	if err != nil {
		return fmt.Errorf("abrindo csv: %w", err)
	}
	defer f.Close()

	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return fmt.Errorf("lendo csv: %w", err)
	}

	if len(rows) == 0 {
		return fmt.Errorf("csv vazio")
	}

	// Tentar criar nova aba (ignora erro caso já exista)
	addReq := &googlesheets.Request{
		AddSheet: &googlesheets.AddSheetRequest{
			Properties: &googlesheets.SheetProperties{Title: sheetName},
		},
	}
	_, _ = srv.Spreadsheets.BatchUpdate(spreadsheetID, &googlesheets.BatchUpdateSpreadsheetRequest{
		Requests: []*googlesheets.Request{addReq},
	}).Context(ctx).Do()

	// Converter linhas do CSV para interface{}
	var values [][]interface{}
	for _, row := range rows {
		iRow := make([]interface{}, len(row))
		for i, cell := range row {
			iRow[i] = cell
		}
		values = append(values, iRow)
	}

	// Escrever na planilha em lote
	vr := &googlesheets.ValueRange{Values: values}
	_, err = srv.Spreadsheets.Values.
		Update(spreadsheetID, sheetName+"!A1", vr).
		ValueInputOption("RAW").
		Context(ctx).
		Do()
	if err != nil {
		return fmt.Errorf("escrevendo na planilha: %w", err)
	}

	return nil
}
```

- [ ] **Step 4: Build para verificar que compila**

```bash
go build ./...
```

Esperado: nenhum erro.

- [ ] **Step 5: Commit**

```bash
git add sheets/ go.mod go.sum
git commit -m "feat(sheets): add Google Sheets export via Service Account"
```

---

## Task 5: Handlers de Sheets Export e Job Stats

**Files:**
- Modify: `web/web.go`

**Mudanças:**
1. Adicionar imports necessários (`encoding/csv`, `sheets` package)
2. Adicionar struct `sheetsExportRequest`
3. Adicionar struct `jobStats`
4. Adicionar handler `sheetsExportHandler`
5. Adicionar handler `jobStatsHandler`
6. Registrar as novas rotas no mux

- [ ] **Step 1: Adicionar imports em web/web.go**

Localizar o bloco de imports (linha ~3) e adicionar as linhas faltantes:

```go
import (
	"context"
	"embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gosom/google-maps-scraper/gmaps"
	sheetsExporter "github.com/gosom/google-maps-scraper/sheets"
)
```

> Nota: O import de `gmaps` é necessário para referenciar os tipos de completude/grade ao contar stats. O import de `sheets` usa alias `sheetsExporter` para evitar conflito com a variável local `sheets`.

- [ ] **Step 2: Adicionar structs e handlers após o handler delete() em web/web.go**

Adicionar após o handler `delete` (busque por `func (s *Server) delete`):

```go
// --- Sheets Export ---

type sheetsExportRequest struct {
	JobID         string `json:"job_id"`
	SpreadsheetID string `json:"spreadsheet_id"`
}

func (s *Server) sheetsExportHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req sheetsExportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "corpo da requisição inválido", http.StatusBadRequest)
		return
	}

	if req.JobID == "" || req.SpreadsheetID == "" {
		http.Error(w, "job_id e spreadsheet_id são obrigatórios", http.StatusBadRequest)
		return
	}

	csvPath, err := s.svc.GetCSV(r.Context(), req.JobID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	job, err := s.svc.Get(r.Context(), req.JobID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	credFile := os.Getenv("GOOGLE_CREDENTIALS_FILE")
	if credFile == "" {
		credFile = "credentials.json"
	}

	if err := sheetsExporter.ExportCSVToSheet(r.Context(), credFile, req.SpreadsheetID, job.Name, csvPath); err != nil {
		http.Error(w, "falha ao exportar: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}

// --- Job Stats ---

type jobStats struct {
	Total       int `json:"total"`
	Completo    int `json:"completo"`
	Parcial     int `json:"parcial"`
	SemTel      int `json:"sem_telefone"`
	Premium     int `json:"premium"`
	Qualificado int `json:"qualificado"`
	Basico      int `json:"basico"`
	Fraco       int `json:"fraco"`
}

func (s *Server) jobStatsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r = requestWithID(r)

	jobID, ok := getIDFromRequest(r)
	if !ok {
		http.Error(w, "id inválido", http.StatusBadRequest)
		return
	}

	csvPath, err := s.svc.GetCSV(r.Context(), jobID.String())
	if err != nil {
		renderJSON(w, http.StatusNotFound, apiError{Code: 404, Message: err.Error()})
		return
	}

	f, err := os.Open(csvPath)
	if err != nil {
		renderJSON(w, http.StatusInternalServerError, apiError{Code: 500, Message: err.Error()})
		return
	}
	defer f.Close()

	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) < 2 {
		renderJSON(w, http.StatusOK, jobStats{})
		return
	}

	// Localizar índices das colunas Completude e Qualificação
	headers := rows[0]
	completudeIdx, gradeIdx := -1, -1
	for i, h := range headers {
		switch h {
		case "Completude":
			completudeIdx = i
		case "Qualificação":
			gradeIdx = i
		}
	}

	stats := jobStats{Total: len(rows) - 1}

	for _, row := range rows[1:] {
		if completudeIdx >= 0 && completudeIdx < len(row) {
			switch row[completudeIdx] {
			case string(gmaps.CompletudeFull):
				stats.Completo++
			case string(gmaps.CompletudeParcial):
				stats.Parcial++
			case string(gmaps.CompletudeNoPhone):
				stats.SemTel++
			}
		}
		if gradeIdx >= 0 && gradeIdx < len(row) {
			switch row[gradeIdx] {
			case string(gmaps.GradePremium):
				stats.Premium++
			case string(gmaps.GradeQualified):
				stats.Qualificado++
			case string(gmaps.GradeBasic):
				stats.Basico++
			case string(gmaps.GradeWeak):
				stats.Fraco++
			}
		}
	}

	renderJSON(w, http.StatusOK, stats)
}
```

- [ ] **Step 3: Registrar as novas rotas no mux dentro de New()**

Localizar o bloco de registros do mux (linha ~53) e adicionar após as rotas existentes:

```go
mux.HandleFunc("/sheets-export", ans.sheetsExportHandler)
mux.HandleFunc("/job-stats/{id}", func(w http.ResponseWriter, r *http.Request) {
    r = requestWithID(r)
    ans.jobStatsHandler(w, r)
})
```

- [ ] **Step 4: Build para verificar que compila**

```bash
go build ./...
```

Esperado: nenhum erro.

- [ ] **Step 5: Commit**

```bash
git add web/web.go
git commit -m "feat(web): add sheets export and job stats endpoints"
```

---

## Task 6: CSS Dark Theme

**Files:**
- Modify: `web/static/css/main.css` (reescrever completamente)

- [ ] **Step 1: Reescrever web/static/css/main.css**

Substituir todo o conteúdo do arquivo:

```css
/* ================================================
   Extrator de Leads — Google Maps  |  Dark Theme
   ================================================ */

:root {
  --bg-main:    #0f172a;
  --bg-panel:   #1e293b;
  --border:     #334155;
  --text:       #e2e8f0;
  --muted:      #94a3b8;
  --blue:       #0ea5e9;
  --green:      #22c55e;
  --yellow:     #f59e0b;
  --red:        #ef4444;
  --sidebar-w:  260px;
}

*, *::before, *::after { box-sizing: border-box; margin: 0; padding: 0; }

body {
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
  background: var(--bg-main);
  color: var(--text);
  height: 100vh;
  overflow: hidden;
  font-size: 13px;
}

/* ---- Layout ---- */
.app { display: flex; height: 100vh; }

/* ---- Sidebar ---- */
.sidebar {
  width: var(--sidebar-w);
  background: var(--bg-panel);
  border-right: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  overflow-y: auto;
  flex-shrink: 0;
}

.sidebar-header {
  padding: 16px;
  border-bottom: 1px solid var(--border);
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  font-weight: 700;
  color: #38bdf8;
  letter-spacing: 1px;
  flex-shrink: 0;
}

.sidebar-section {
  padding: 16px;
  border-bottom: 1px solid var(--border);
}

.section-label {
  font-size: 10px;
  font-weight: 600;
  color: var(--muted);
  letter-spacing: 1px;
  margin-bottom: 12px;
}

/* ---- Form ---- */
.form-group { margin-bottom: 10px; }

.form-group label {
  display: block;
  font-size: 11px;
  color: var(--muted);
  margin-bottom: 4px;
}

.form-group input,
.form-group select,
.form-group textarea {
  width: 100%;
  background: var(--bg-main);
  border: 1px solid var(--border);
  border-radius: 4px;
  padding: 6px 8px;
  color: var(--text);
  font-size: 12px;
  outline: none;
  transition: border-color 0.15s;
  font-family: inherit;
}

.form-group input:focus,
.form-group textarea:focus { border-color: var(--blue); }

.form-group textarea { resize: vertical; }

.form-group.checkbox-group {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-direction: row;
}

.form-group.checkbox-group label {
  margin-bottom: 0;
  font-size: 12px;
  color: var(--text);
  cursor: pointer;
}

.form-group input[type="checkbox"] {
  width: auto;
  accent-color: var(--blue);
}

/* ---- Buttons ---- */
.btn-primary {
  width: 100%;
  background: var(--blue);
  color: #fff;
  border: none;
  border-radius: 6px;
  padding: 9px;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  margin-top: 8px;
  transition: background 0.15s;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
}

.btn-primary:hover { background: #0284c7; }

.btn-sm {
  font-size: 10px;
  padding: 3px 7px;
  border-radius: 3px;
  border: none;
  cursor: pointer;
  font-weight: 600;
  transition: opacity 0.15s;
  font-family: inherit;
}
.btn-sm:hover { opacity: 0.8; }

.btn-csv     { background: #166534; color: #86efac; }
.btn-sheets  { background: #1e3a5f; color: #38bdf8; }
.btn-delete  { background: transparent; color: var(--red); border: 1px solid #ef444440; }

/* ---- Advanced (details/summary) ---- */
.advanced { margin-top: 12px; }

.advanced summary {
  font-size: 11px;
  color: var(--muted);
  cursor: pointer;
  user-select: none;
  padding: 4px 0;
  list-style: none;
}

.advanced summary:hover { color: var(--text); }
.advanced summary::before { content: '⚙ '; }

/* ---- Job cards (sidebar) ---- */
.job-card {
  background: var(--bg-main);
  border-radius: 6px;
  padding: 10px;
  margin-bottom: 8px;
  cursor: pointer;
  border: 1px solid transparent;
  transition: border-color 0.15s;
}

.job-card:hover  { border-color: var(--border); }
.job-card.active { border-color: var(--blue); }

.job-card-name {
  font-size: 11px;
  color: var(--text);
  font-weight: 500;
  margin-bottom: 5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.job-card-meta {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 6px;
}

.job-card-date { font-size: 9px; color: var(--muted); }

.job-card-actions { display: flex; gap: 4px; flex-wrap: wrap; }

/* ---- Status badges ---- */
.status-badge {
  font-size: 9px;
  padding: 2px 6px;
  border-radius: 3px;
  font-weight: 600;
  display: inline-block;
}

.status-ok       { background: #166534; color: #86efac; }
.status-working  { background: #713f12; color: #fde68a; }
.status-pending  { background: var(--bg-panel); color: var(--muted); border: 1px solid var(--border); }
.status-failed   { background: #7f1d1d; color: #fca5a5; }

/* ---- Main content ---- */
.main { flex: 1; padding: 20px; overflow-y: auto; display: flex; flex-direction: column; gap: 16px; }

.stats-row {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 12px;
}

.stat-card {
  background: var(--bg-panel);
  border-radius: 8px;
  padding: 16px;
  border-left: 3px solid;
}

.stat-blue   { border-color: var(--blue); }
.stat-green  { border-color: var(--green); }
.stat-yellow { border-color: var(--yellow); }
.stat-red    { border-color: var(--red); }

.stat-label {
  font-size: 9px;
  font-weight: 600;
  color: var(--muted);
  letter-spacing: 1px;
  margin-bottom: 8px;
}

.stat-value { font-size: 28px; font-weight: 700; }
.stat-blue   .stat-value { color: var(--blue); }
.stat-green  .stat-value { color: var(--green); }
.stat-yellow .stat-value { color: var(--yellow); }
.stat-red    .stat-value { color: var(--red); }

.main-hint {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  color: var(--muted);
  line-height: 2;
  font-size: 14px;
  gap: 4px;
}

/* ---- Error messages ---- */
.error-message {
  color: var(--red);
  font-size: 11px;
  margin-bottom: 8px;
  min-height: 0;
}

/* ---- HTMX spinner ---- */
.htmx-indicator { display: none; }
.htmx-request .htmx-indicator { display: inline; }

.spinner {
  display: inline-block;
  animation: spin 0.8s linear infinite;
}

@keyframes spin { to { transform: rotate(360deg); } }

/* ---- Scrollbar dark ---- */
::-webkit-scrollbar { width: 6px; }
::-webkit-scrollbar-track { background: var(--bg-main); }
::-webkit-scrollbar-thumb { background: var(--border); border-radius: 3px; }
::-webkit-scrollbar-thumb:hover { background: var(--muted); }
```

- [ ] **Step 2: Build para verificar que compila (CSS não compila, mas verifica que embed ainda funciona)**

```bash
go build ./...
```

Esperado: nenhum erro.

- [ ] **Step 3: Commit**

```bash
git add web/static/css/main.css
git commit -m "feat(ui): dark theme CSS — sidebar layout, stats cards, job cards"
```

---

## Task 7: HTML — Dashboard Escuro

**Files:**
- Modify: `web/static/templates/index.html` (reescrever completamente)

- [ ] **Step 1: Reescrever web/static/templates/index.html**

Substituir todo o conteúdo do arquivo:

```html
<!DOCTYPE html>
<html lang="pt-BR">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Extrator de Leads — Google Maps</title>
  <link rel="stylesheet" href="/static/css/main.css">
  <script src="https://cdnjs.cloudflare.com/ajax/libs/htmx/1.9.6/htmx.min.js"></script>
</head>
<body>
<div class="app">

  <!-- ===== SIDEBAR ===== -->
  <aside class="sidebar">

    <div class="sidebar-header">
      <span>🗺</span>
      <span>EXTRATOR MAPS</span>
    </div>

    <!-- Formulário de nova busca -->
    <div class="sidebar-section">
      <div class="section-label">NOVA BUSCA</div>
      <div id="error-container" class="error-message"></div>

      <form
        hx-post="/scrape"
        hx-target="#job-list"
        hx-swap="afterbegin"
        hx-indicator="#spinner"
        hx-on::before-request="document.getElementById('error-container').innerHTML=''"
        hx-on::after-request="if(!event.detail.successful){document.getElementById('error-container').innerHTML=event.detail.xhr.responseText}"
      >
        <div class="form-group">
          <label for="nicho">Tipo de negócio</label>
          <input type="text" id="nicho" name="nicho"
                 placeholder="ex: pizzaria, dentista, academia…"
                 value="{{.Nicho}}" required>
        </div>

        <div class="form-group">
          <label for="cidade">Cidade / Estado</label>
          <input type="text" id="cidade" name="cidade"
                 placeholder="ex: São Paulo, SP"
                 value="{{.Cidade}}" required>
        </div>

        <div class="form-group">
          <label for="name">Nome da busca</label>
          <input type="text" id="name" name="name"
                 placeholder="gerado automaticamente"
                 value="{{.Name}}">
        </div>

        <button type="submit" class="btn-primary">
          <span id="spinner" class="htmx-indicator spinner">⟳</span>
          ▶ Extrair Leads
        </button>

        <details class="advanced">
          <summary>Configurações avançadas</summary>

          <div class="form-group" style="margin-top:10px">
            <label for="lang">Idioma</label>
            <input type="text" id="lang" name="lang" value="{{.Language}}" maxlength="2">
          </div>

          <div class="form-group">
            <label for="zoom">Zoom do mapa</label>
            <input type="number" id="zoom" name="zoom" value="{{.Zoom}}" min="1" max="21">
          </div>

          <div class="form-group">
            <label for="depth">Profundidade</label>
            <input type="number" id="depth" name="depth" value="{{.Depth}}" min="1">
          </div>

          <div class="form-group">
            <label for="maxtime">Tempo máximo</label>
            <input type="text" id="maxtime" name="maxtime" value="{{.MaxTime}}">
          </div>

          <div class="form-group">
            <label for="latitude">Latitude</label>
            <input type="number" step="any" id="latitude" name="latitude" value="{{.Lat}}">
          </div>

          <div class="form-group">
            <label for="longitude">Longitude</label>
            <input type="number" step="any" id="longitude" name="longitude" value="{{.Lon}}">
          </div>

          <div class="form-group">
            <label for="radius">Raio (metros)</label>
            <input type="number" id="radius" name="radius" value="{{.Radius}}">
          </div>

          <div class="form-group checkbox-group">
            <input type="checkbox" id="fastmode" name="fastmode" {{if .FastMode}}checked{{end}}>
            <label for="fastmode">Modo rápido (BETA)</label>
          </div>

          <div class="form-group checkbox-group">
            <input type="checkbox" id="email" name="email" {{if .Email}}checked{{end}}>
            <label for="email">Extrair emails</label>
          </div>

          <div class="form-group">
            <label for="proxies">Proxies (um por linha)</label>
            <textarea id="proxies" name="proxies" rows="3"
                      placeholder="https://user:pass@proxy:443">{{.ProxiesString}}</textarea>
          </div>
        </details>
      </form>
    </div>

    <!-- Lista de buscas recentes -->
    <div class="sidebar-section" style="flex:1">
      <div class="section-label">BUSCAS RECENTES</div>
      <div id="job-list" hx-get="/jobs" hx-trigger="load, every 10s">
        <!-- cards inseridos pelo HTMX -->
      </div>
    </div>

  </aside>

  <!-- ===== MAIN ===== -->
  <main class="main">

    <div class="stats-row">
      <div class="stat-card stat-blue">
        <div class="stat-label">TOTAL DE LEADS</div>
        <div class="stat-value" id="stat-total">—</div>
      </div>
      <div class="stat-card stat-green">
        <div class="stat-label">PREMIUM + QUALIFICADOS</div>
        <div class="stat-value" id="stat-qualified">—</div>
      </div>
      <div class="stat-card stat-yellow">
        <div class="stat-label">BÁSICOS</div>
        <div class="stat-value" id="stat-basic">—</div>
      </div>
      <div class="stat-card stat-red">
        <div class="stat-label">FRACOS / SEM TELEFONE</div>
        <div class="stat-value" id="stat-weak">—</div>
      </div>
    </div>

    <div class="main-hint" id="main-hint">
      <p>← Selecione uma busca concluída na barra lateral</p>
      <p>para ver as estatísticas de qualificação</p>
    </div>

  </main>
</div>

<script>
// Carrega as estatísticas de um job e atualiza os cards
function loadStats(jobId) {
  document.getElementById('main-hint').style.display = 'none';
  fetch('/job-stats/' + jobId)
    .then(r => r.json())
    .then(d => {
      document.getElementById('stat-total').textContent     = d.total || 0;
      document.getElementById('stat-qualified').textContent = (d.premium || 0) + (d.qualificado || 0);
      document.getElementById('stat-basic').textContent     = d.basico || 0;
      document.getElementById('stat-weak').textContent      = (d.fraco || 0) + (d.sem_telefone || 0);
    })
    .catch(() => {});
}

// Exporta um job para o Google Sheets
function exportToSheets(event, jobId) {
  event.stopPropagation();
  const sid = prompt('Cole o ID da planilha Google Sheets:\n(parte da URL entre /d/ e /edit)');
  if (!sid || !sid.trim()) return;
  fetch('/sheets-export', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ job_id: jobId, spreadsheet_id: sid.trim() })
  }).then(r => {
    if (r.ok) alert('✓ Exportado para Google Sheets!');
    else r.text().then(t => alert('Erro: ' + t));
  }).catch(e => alert('Erro de conexão: ' + e));
}
</script>
</body>
</html>
```

- [ ] **Step 2: Build para verificar que compila**

```bash
go build ./...
```

Esperado: nenhum erro.

- [ ] **Step 3: Commit**

```bash
git add web/static/templates/index.html
git commit -m "feat(ui): dark dashboard HTML — sidebar with nicho+cidade form, stats cards"
```

---

## Task 8: Templates de Job Cards

**Files:**
- Modify: `web/static/templates/job_row.html` (reescrever)
- Modify: `web/static/templates/job_rows.html` (reescrever)

Os templates recebem um `Job` struct com campos: `ID`, `Name`, `Date`, `Status`.

- [ ] **Step 1: Reescrever web/static/templates/job_row.html**

```html
<div class="job-card" onclick="loadStats('{{.ID}}')">
  <div class="job-card-name" title="{{.Name}}">{{.Name}}</div>
  <div class="job-card-meta">
    <span class="job-card-date">{{.Date.Format "02/01 15:04"}}</span>
    <span class="status-badge status-{{.Status}}">
      {{if eq .Status "ok"}}✓ concluído
      {{else if eq .Status "working"}}⟳ extraindo
      {{else if eq .Status "pending"}}⏳ aguardando
      {{else}}✗ erro{{end}}
    </span>
  </div>
  {{if eq .Status "ok"}}
  <div class="job-card-actions">
    <a href="/download?id={{.ID}}" download
       class="btn-sm btn-csv"
       onclick="event.stopPropagation()">↓ CSV</a>
    <button class="btn-sm btn-sheets"
            onclick="exportToSheets(event, '{{.ID}}')">📊 Sheets</button>
    <button class="btn-sm btn-delete"
            hx-delete="/delete?id={{.ID}}"
            hx-target="closest .job-card"
            hx-swap="outerHTML"
            hx-confirm="Excluir esta busca?"
            onclick="event.stopPropagation()">✕</button>
  </div>
  {{else}}
  <div class="job-card-actions">
    <button class="btn-sm btn-delete"
            hx-delete="/delete?id={{.ID}}"
            hx-target="closest .job-card"
            hx-swap="outerHTML"
            hx-confirm="Excluir esta busca?"
            onclick="event.stopPropagation()">✕ Excluir</button>
  </div>
  {{end}}
</div>
```

- [ ] **Step 2: Reescrever web/static/templates/job_rows.html**

```html
{{range .}}
<div class="job-card" onclick="loadStats('{{.ID}}')">
  <div class="job-card-name" title="{{.Name}}">{{.Name}}</div>
  <div class="job-card-meta">
    <span class="job-card-date">{{.Date.Format "02/01 15:04"}}</span>
    <span class="status-badge status-{{.Status}}">
      {{if eq .Status "ok"}}✓ concluído
      {{else if eq .Status "working"}}⟳ extraindo
      {{else if eq .Status "pending"}}⏳ aguardando
      {{else}}✗ erro{{end}}
    </span>
  </div>
  {{if eq .Status "ok"}}
  <div class="job-card-actions">
    <a href="/download?id={{.ID}}" download
       class="btn-sm btn-csv"
       onclick="event.stopPropagation()">↓ CSV</a>
    <button class="btn-sm btn-sheets"
            onclick="exportToSheets(event, '{{.ID}}')">📊 Sheets</button>
    <button class="btn-sm btn-delete"
            hx-delete="/delete?id={{.ID}}"
            hx-target="closest .job-card"
            hx-swap="outerHTML"
            hx-confirm="Excluir esta busca?"
            onclick="event.stopPropagation()">✕</button>
  </div>
  {{else}}
  <div class="job-card-actions">
    <button class="btn-sm btn-delete"
            hx-delete="/delete?id={{.ID}}"
            hx-target="closest .job-card"
            hx-swap="outerHTML"
            hx-confirm="Excluir esta busca?"
            onclick="event.stopPropagation()">✕ Excluir</button>
  </div>
  {{end}}
</div>
{{end}}
```

- [ ] **Step 3: Build final e testes**

```bash
go build ./...
go test ./gmaps/... -v
```

Esperado: build sem erros, todos os testes PASS.

- [ ] **Step 4: Rebuild do binário**

```bash
go build -o google-maps-scraper.exe .
```

- [ ] **Step 5: Smoke test manual**

```bash
./google-maps-scraper.exe --web
```

Abrir `http://localhost:8080` e verificar:
- [ ] UI dark dashboard aparece com sidebar e cards de estatísticas
- [ ] Formulário mostra "Tipo de negócio" e "Cidade / Estado" (não mais "Keywords")
- [ ] "Nome da busca" fica vazio (será gerado automaticamente)
- [ ] Buscas recentes aparecem como cards na sidebar (não como tabela)

- [ ] **Step 6: Commit final**

```bash
git add web/static/templates/job_row.html web/static/templates/job_rows.html
git commit -m "feat(ui): job cards sidebar with CSV download, Sheets export and stats"
```

---

## Configuração do Google Sheets (pós-implementação)

Para usar o botão `📊 Sheets`, o usuário precisa:

1. Criar um projeto no [Google Cloud Console](https://console.cloud.google.com/)
2. Ativar a API **Google Sheets API**
3. Criar uma **Service Account** e baixar o JSON de credenciais
4. Salvar como `credentials.json` na raiz do projeto (junto do `google-maps-scraper.exe`)
5. Compartilhar a planilha destino com o email da Service Account (ex: `bot@projeto.iam.gserviceaccount.com`)
6. O ID da planilha fica na URL: `https://docs.google.com/spreadsheets/d/**ID_AQUI**/edit`

---

## Checklist de Cobertura da Spec

- [x] UI dark dashboard com sidebar — Tasks 6, 7
- [x] Busca com campos Tipo de negócio + Cidade/Estado — Tasks 3, 7
- [x] "Nome da busca" gerado automaticamente — Task 3
- [x] Badge de completude (completo/parcial/sem telefone) — Task 1, 2
- [x] Lead score calculado e exportado — Tasks 1, 2
- [x] Leads sem telefone sempre FRACO — Task 1 (regra de bloqueio)
- [x] CSV com colunas em português — Task 2
- [x] Exportação para Google Sheets — Tasks 4, 5, 8
- [x] Cards de estatísticas por job — Tasks 5, 7
