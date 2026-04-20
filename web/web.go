package web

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
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gosom/google-maps-scraper/gmaps"
	sheetsExporter "github.com/gosom/google-maps-scraper/sheets"
)

//go:embed static
var static embed.FS

type Server struct {
	tmpl map[string]*template.Template
	srv  *http.Server
	svc  *Service
}

func New(svc *Service, addr string) (*Server, error) {
	ans := Server{
		svc:  svc,
		tmpl: make(map[string]*template.Template),
		srv: &http.Server{
			Addr:              addr,
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       60 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       120 * time.Second,
			MaxHeaderBytes:    1 << 20,
		},
	}

	staticFS, err := fs.Sub(static, "static")
	if err != nil {
		return nil, err
	}

	fileServer := http.FileServer(http.FS(staticFS))
	mux := http.NewServeMux()

	mux.Handle("/static/", http.StripPrefix("/static/", fileServer))
	mux.HandleFunc("/scrape", ans.scrape)
	mux.HandleFunc("/download", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)

		ans.download(w, r)
	})
	mux.HandleFunc("/delete", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)

		ans.delete(w, r)
	})
	mux.HandleFunc("/jobs", ans.getJobs)
	mux.HandleFunc("/", ans.index)

	// api routes
	mux.HandleFunc("/api/docs", ans.redocHandler)
	mux.HandleFunc("/api/v1/jobs", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			ans.apiScrape(w, r)
		case http.MethodGet:
			ans.apiGetJobs(w, r)
		default:
			ans := apiError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}

			renderJSON(w, http.StatusMethodNotAllowed, ans)
		}
	})

	mux.HandleFunc("/api/v1/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)

		switch r.Method {
		case http.MethodGet:
			ans.apiGetJob(w, r)
		case http.MethodDelete:
			ans.apiDeleteJob(w, r)
		default:
			ans := apiError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}

			renderJSON(w, http.StatusMethodNotAllowed, ans)
		}
	})

	mux.HandleFunc("/api/v1/jobs/{id}/download", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)

		if r.Method != http.MethodGet {
			ans := apiError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}

			renderJSON(w, http.StatusMethodNotAllowed, ans)

			return
		}

		ans.download(w, r)
	})

	mux.HandleFunc("/sheets-export", ans.sheetsExportHandler)
	mux.HandleFunc("/job-stats/{id}", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)
		ans.jobStatsHandler(w, r)
	})
	mux.HandleFunc("/job-leads/{id}", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)
		ans.jobLeadsHandler(w, r)
	})

	handler := securityHeaders(mux)
	ans.srv.Handler = handler

	tmplsKeys := []string{
		"static/templates/index.html",
		"static/templates/job_rows.html",
		"static/templates/job_row.html",
		"static/templates/redoc.html",
	}

	for _, key := range tmplsKeys {
		tmp, err := template.ParseFS(static, key)
		if err != nil {
			return nil, err
		}

		ans.tmpl[key] = tmp
	}

	return &ans, nil
}

func (s *Server) Start(ctx context.Context) error {
	go func() {
		<-ctx.Done()

		err := s.srv.Shutdown(context.Background())
		if err != nil {
			log.Println(err)

			return
		}

		log.Println("server stopped")
	}()

	fmt.Fprintf(os.Stderr, "visit http://localhost%s\n", s.srv.Addr)

	err := s.srv.ListenAndServe()
	if err != nil && err != http.ErrServerClosed {
		return err
	}

	return nil
}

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

type ctxKey string

const idCtxKey ctxKey = "id"

func requestWithID(r *http.Request) *http.Request {
	id := r.PathValue("id")
	if id == "" {
		id = r.URL.Query().Get("id")
	}

	parsed, err := uuid.Parse(id)
	if err == nil {
		r = r.WithContext(context.WithValue(r.Context(), idCtxKey, parsed))
	}

	return r
}

func getIDFromRequest(r *http.Request) (uuid.UUID, bool) {
	id, ok := r.Context().Value(idCtxKey).(uuid.UUID)

	return id, ok
}

//nolint:gocritic // this is used in template
func (f formData) ProxiesString() string {
	return strings.Join(f.Proxies, "\n")
}

//nolint:gocritic // this is used in template
func (f formData) KeywordsString() string {
	return strings.Join(f.Keywords, "\n")
}

// slugify converte uma string em slug para nome de busca.
// Ex: "São Paulo, SP" → "sao-paulo-sp"
func slugify(s string) string {
	// ToLower runs first so only lowercase replacement entries are needed.
	s = strings.ToLower(s)
	replacer := strings.NewReplacer(
		"ã", "a", "â", "a", "á", "a", "à", "a",
		"ê", "e", "é", "e", "è", "e",
		"î", "i", "í", "i",
		"õ", "o", "ô", "o", "ó", "o",
		"û", "u", "ú", "u", "ü", "u",
		"ç", "c",
		",", "", ".", "", "/", "-", " ", "-",
	)
	s = replacer.Replace(s)
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return strings.Trim(s, "-")
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)

		return
	}

	tmpl, ok := s.tmpl["static/templates/index.html"]
	if !ok {
		http.Error(w, "missing tpl", http.StatusInternalServerError)

		return
	}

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

	_ = tmpl.Execute(w, data)
}

func (s *Server) scrape(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)

		return
	}

	err := r.ParseForm()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	newJob := Job{
		ID:     uuid.New().String(),
		Date:   time.Now().UTC(),
		Status: StatusPending,
		Data:   JobData{},
	}

	// maxtime is required and must be a valid duration — we cannot safely default it.
	// zoom, radius, and depth use graceful fallbacks because their defaults are well-known.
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

	keyword := nicho + " em " + cidade
	newJob.Data.Keywords = []string{keyword}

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

	err = newJob.Validate()
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)

		return
	}

	err = s.svc.Create(r.Context(), &newJob)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	tmpl, ok := s.tmpl["static/templates/job_row.html"]
	if !ok {
		http.Error(w, "missing tpl", http.StatusInternalServerError)

		return
	}

	_ = tmpl.Execute(w, newJob)
}

func (s *Server) getJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)

		return
	}

	tmpl, ok := s.tmpl["static/templates/job_rows.html"]
	if !ok {
		http.Error(w, "missing tpl", http.StatusInternalServerError)
		return
	}

	jobs, err := s.svc.All(context.Background())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	_ = tmpl.Execute(w, jobs)
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)

		return
	}

	ctx := r.Context()

	id, ok := getIDFromRequest(r)
	if !ok {
		http.Error(w, "Invalid ID", http.StatusUnprocessableEntity)

		return
	}

	filePath, err := s.svc.GetCSV(ctx, id.String())
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	file, err := os.Open(filePath)
	if err != nil {
		http.Error(w, "Failed to open file", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	fileName := filepath.Base(filePath)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", fileName))
	w.Header().Set("Content-Type", "text/csv")

	_, err = io.Copy(w, file)
	if err != nil {
		http.Error(w, "Failed to send file", http.StatusInternalServerError)
		return
	}
}

func (s *Server) delete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)

		return
	}

	deleteID, ok := getIDFromRequest(r)
	if !ok {
		http.Error(w, "Invalid ID", http.StatusUnprocessableEntity)

		return
	}

	err := s.svc.Delete(r.Context(), deleteID.String())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	w.WriteHeader(http.StatusOK)
}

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

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type apiScrapeRequest struct {
	Name string
	JobData
}

type apiScrapeResponse struct {
	ID string `json:"id"`
}

func (s *Server) redocHandler(w http.ResponseWriter, _ *http.Request) {
	tmpl, ok := s.tmpl["static/templates/redoc.html"]
	if !ok {
		http.Error(w, "missing tpl", http.StatusInternalServerError)

		return
	}

	_ = tmpl.Execute(w, nil)
}

func (s *Server) apiScrape(w http.ResponseWriter, r *http.Request) {
	var req apiScrapeRequest

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		ans := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusUnprocessableEntity, ans)

		return
	}

	newJob := Job{
		ID:     uuid.New().String(),
		Name:   req.Name,
		Date:   time.Now().UTC(),
		Status: StatusPending,
		Data:   req.JobData,
	}

	// convert to seconds
	newJob.Data.MaxTime *= time.Second

	err = newJob.Validate()
	if err != nil {
		ans := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusUnprocessableEntity, ans)

		return
	}

	err = s.svc.Create(r.Context(), &newJob)
	if err != nil {
		ans := apiError{
			Code:    http.StatusInternalServerError,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusInternalServerError, ans)

		return
	}

	ans := apiScrapeResponse{
		ID: newJob.ID,
	}

	renderJSON(w, http.StatusCreated, ans)
}

func (s *Server) apiGetJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.svc.All(r.Context())
	if err != nil {
		apiError := apiError{
			Code:    http.StatusInternalServerError,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusInternalServerError, apiError)

		return
	}

	renderJSON(w, http.StatusOK, jobs)
}

func (s *Server) apiGetJob(w http.ResponseWriter, r *http.Request) {
	id, ok := getIDFromRequest(r)
	if !ok {
		apiError := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: "Invalid ID",
		}

		renderJSON(w, http.StatusUnprocessableEntity, apiError)

		return
	}

	job, err := s.svc.Get(r.Context(), id.String())
	if err != nil {
		apiError := apiError{
			Code:    http.StatusNotFound,
			Message: http.StatusText(http.StatusNotFound),
		}

		renderJSON(w, http.StatusNotFound, apiError)

		return
	}

	renderJSON(w, http.StatusOK, job)
}

func (s *Server) apiDeleteJob(w http.ResponseWriter, r *http.Request) {
	id, ok := getIDFromRequest(r)
	if !ok {
		apiError := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: "Invalid ID",
		}

		renderJSON(w, http.StatusUnprocessableEntity, apiError)

		return
	}

	err := s.svc.Delete(r.Context(), id.String())
	if err != nil {
		apiError := apiError{
			Code:    http.StatusInternalServerError,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusInternalServerError, apiError)

		return
	}

	w.WriteHeader(http.StatusOK)
}

// --- Job Leads ---

type leadRow struct {
	Nome         string `json:"nome"`
	Categoria    string `json:"categoria"`
	Telefone     string `json:"telefone"`
	Site         string `json:"site"`
	Email        string `json:"email"`
	Cidade       string `json:"cidade"`
	Estado       string `json:"estado"`
	Avaliacao    string `json:"avaliacao"`
	NAvaliacoes  string `json:"n_avaliacoes"`
	Completude   string `json:"completude"`
	Qualificacao string `json:"qualificacao"`
	Pontuacao    string `json:"pontuacao"`
	Link         string `json:"link"`
}

type leadsResponse struct {
	Total    int       `json:"total"`
	Filtered int       `json:"filtered"`
	Leads    []leadRow `json:"leads"`
}

func safeCol(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

func (s *Server) jobLeadsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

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
		renderJSON(w, http.StatusOK, leadsResponse{Leads: []leadRow{}})
		return
	}

	// CSV columns: 0=Nome 1=Categoria 2=Telefone 3=Site 4=Email 5=Endereço 6=Cidade
	// 7=Estado 8=CEP 9=Avaliação 10=Nº Avaliações 11=Fotos 12=Horário 13=Status
	// 14=Completude 15=Qualificação 16=Pontuação 17=Link

	gradeFilter := r.URL.Query().Get("grade")
	searchQuery := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	sortBy := r.URL.Query().Get("sort")
	sortOrder := r.URL.Query().Get("order")

	if sortBy == "" {
		sortBy = "pontuacao"
	}
	if sortOrder == "" {
		sortOrder = "desc"
	}

	total := len(rows) - 1
	leads := make([]leadRow, 0, total)

	for _, row := range rows[1:] {
		qual := safeCol(row, 15)
		nome := safeCol(row, 0)

		if gradeFilter != "" && qual != gradeFilter {
			continue
		}
		if searchQuery != "" && !strings.Contains(strings.ToLower(nome), searchQuery) {
			continue
		}

		leads = append(leads, leadRow{
			Nome:         nome,
			Categoria:    safeCol(row, 1),
			Telefone:     safeCol(row, 2),
			Site:         safeCol(row, 3),
			Email:        safeCol(row, 4),
			Cidade:       safeCol(row, 6),
			Estado:       safeCol(row, 7),
			Avaliacao:    safeCol(row, 9),
			NAvaliacoes:  safeCol(row, 10),
			Completude:   safeCol(row, 14),
			Qualificacao: qual,
			Pontuacao:    safeCol(row, 16),
			Link:         safeCol(row, 17),
		})
	}

	sort.Slice(leads, func(i, j int) bool {
		desc := sortOrder == "desc"
		switch sortBy {
		case "nome":
			if desc {
				return leads[i].Nome > leads[j].Nome
			}
			return leads[i].Nome < leads[j].Nome
		case "avaliacao":
			ai, _ := strconv.ParseFloat(leads[i].Avaliacao, 64)
			aj, _ := strconv.ParseFloat(leads[j].Avaliacao, 64)
			if desc {
				return ai > aj
			}
			return ai < aj
		case "avaliacoes":
			ai, _ := strconv.Atoi(leads[i].NAvaliacoes)
			aj, _ := strconv.Atoi(leads[j].NAvaliacoes)
			if desc {
				return ai > aj
			}
			return ai < aj
		default: // pontuacao
			pi, _ := strconv.Atoi(leads[i].Pontuacao)
			pj, _ := strconv.Atoi(leads[j].Pontuacao)
			if desc {
				return pi > pj
			}
			return pi < pj
		}
	})

	renderJSON(w, http.StatusOK, leadsResponse{
		Total:    total,
		Filtered: len(leads),
		Leads:    leads,
	})
}

func renderJSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)

	_ = json.NewEncoder(w).Encode(data)
}

func formatDate(t time.Time) string {
	return t.Format("Jan 02, 2006 15:04:05")
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-XSS-Protection", "1; mode=block")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; "+
				"script-src 'self' cdn.redoc.ly cdnjs.cloudflare.com 'unsafe-inline' 'unsafe-eval'; "+
				"worker-src 'self' blob:; "+
				"style-src 'self' 'unsafe-inline' fonts.googleapis.com; "+
				"img-src 'self' data: cdn.redoc.ly; "+
				"font-src 'self' fonts.gstatic.com; "+
				"connect-src 'self'")

		next.ServeHTTP(w, r)
	})
}
