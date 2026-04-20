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
		ReviewCount:  30,
		Images:       make([]gmaps.Image, 8),
		OpenHours:    map[string][]string{"Monday": {"09:00-18:00"}},
		UserReviews: []gmaps.Review{
			{Description: "muito bom atendimento!", When: "há 3 dias"},
			{Description: "recomendo bastante!", When: "há 1 semana"},
		},
	}

	ls := gmaps.CalculateLeadScore(e)

	require.Equal(t, gmaps.CompletudeFull, ls.Completude)
	require.GreaterOrEqual(t, ls.Score, 50)
	require.Less(t, ls.Score, 75)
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
	// Negócio sem site: teto é BÁSICO. Precisa de volume mínimo de avaliações
	// para atingir os 40 pts necessários para o grade BÁSICO sem site.
	e := &gmaps.Entry{
		Phone:        "(21) 5555-6666",
		Address:      "Rua B, 200",
		ReviewRating: 4.1,
		ReviewCount:  50,
		OpenHours:    map[string][]string{"Tuesday": {"10:00-19:00"}},
	}

	ls := gmaps.CalculateLeadScore(e)

	require.GreaterOrEqual(t, ls.Score, 40)
	require.Less(t, ls.Score, 75)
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
