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
	GradePremium   Grade = "PREMIUM"
	GradeQualified Grade = "QUALIFICADO"
	GradeBasic     Grade = "BÁSICO"
	GradeWeak      Grade = "FRACO"
)

// LeadScore agrega completude e pontuação de qualificação de um lead.
type LeadScore struct {
	Score      int
	Grade      Grade
	Completude Completude
}

// CalculateLeadScore calcula o LeadScore de um Entry.
// Regras de bloqueio:
//   - Sem telefone → FRACO forçado (sem score)
//   - Sem site → máximo BÁSICO (negócios B2B precisam ter presença digital)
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

	// Volume de avaliações — proxy de porte do negócio (max +25)
	switch {
	case e.ReviewCount >= 200:
		score += 25
	case e.ReviewCount >= 50:
		score += 15
	case e.ReviewCount >= 20:
		score += 8
	}

	// Faixa de preço — indica ticket médio do estabelecimento (max +15)
	switch {
	case strings.Contains(e.PriceRange, "$$$$") || strings.Contains(e.PriceRange, "$$$"):
		score += 15
	case strings.Contains(e.PriceRange, "$$"):
		score += 8
	}

	// Fotos (max +20)
	if len(e.Images) > 5 {
		score += 10
		if len(e.Images) > 20 {
			score += 10
		}
	}

	// Avaliação média (max +15)
	if e.ReviewRating >= 4.0 {
		score += 15
	}

	// Avaliações recentes (max +10)
	if hasRecentReviews(e.UserReviews) {
		score += 10
	}

	// Sentimento positivo nos comentários (max +5)
	if hasPositiveSentiment(e.UserReviews) {
		score += 5
	}

	// Horários preenchidos (max +5)
	if len(e.OpenHours) > 0 {
		score += 5
	}

	// Descrição do negócio (max +3)
	if e.Description != "" {
		score += 3
	}

	// Popular times disponível (max +3)
	if len(e.PopularTimes) > 0 {
		score += 3
	}

	// Tem site (max +5)
	if e.WebSite != "" {
		score += 5
	}

	// Tem endereço (max +3)
	if e.Address != "" {
		score += 3
	}

	// Tem telefone — já confirmado acima (max +3)
	score += 3

	if score > 100 {
		score = 100
	}

	ls.Score = score

	// Sem site: teto em BÁSICO — negócios sem presença digital raramente
	// têm budget para serviços B2B de médio/alto valor.
	if e.WebSite == "" {
		switch {
		case score >= 40:
			ls.Grade = GradeBasic
		default:
			ls.Grade = GradeWeak
		}
		return ls
	}

	switch {
	case score >= 75:
		ls.Grade = GradePremium
	case score >= 50:
		ls.Grade = GradeQualified
	case score >= 30:
		ls.Grade = GradeBasic
	default:
		ls.Grade = GradeWeak
	}

	return ls
}

// hasRecentReviews retorna true se alguma avaliação foi feita recentemente (~30 dias).
// Usa o campo When que é uma string relativa como "há 2 dias", "há 1 semana".
func hasRecentReviews(reviews []Review) bool {
	// recentIndicators uses substring matching against relative date strings
	// (e.g. "há 2 dias", "1 week ago"). This is a heuristic — it may produce
	// false positives if these substrings appear incidentally in review text.
	recentIndicators := []string{
		"hora", "dia", "semana",
		"hour", "day", "week",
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

		// Require at least 2 positive reviews to reduce noise from single outliers.
		if count >= 2 {
			return true
		}
	}

	return false
}
