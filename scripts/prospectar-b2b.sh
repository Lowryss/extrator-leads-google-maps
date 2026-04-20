#!/usr/bin/env bash
# ================================================================
#  PROSPECTADOR B2B — Alto Ticket (1-2K+)
#  Modo: Grid por cidade + extração de e-mail + score qualificado
#
#  USO: ./prospectar-b2b.sh [cidade] [celula_km]
#       ./prospectar-b2b.sh sao-paulo 1.0
#       ./prospectar-b2b.sh rio 2.0
# ================================================================
set -euo pipefail

SCRAPER="${SCRAPER_BIN:-./google-maps-scraper}"
QUERIES="${QUERIES_FILE:-../queries-alto-ticket.txt}"
OUTPUT_DIR="${OUTPUT_DIR:-../resultados}"
CIDADE="${1:-}"
CELL="${2:-1.0}"

mkdir -p "$OUTPUT_DIR"

declare -A BBOXES=(
  ["sao-paulo"]="-23.70,-46.83,-23.40,-46.36"
  ["sp-grande"]="-24.01,-46.83,-23.35,-46.36"
  ["rio"]="-23.08,-43.80,-22.74,-43.10"
  ["belo-horizonte"]="-20.10,-44.10,-19.77,-43.85"
  ["curitiba"]="-25.63,-49.42,-25.32,-49.18"
  ["porto-alegre"]="-30.28,-51.33,-29.94,-51.06"
  ["brasilia"]="-15.93,-48.28,-15.51,-47.80"
  ["salvador"]="-13.05,-38.65,-12.83,-38.37"
  ["fortaleza"]="-3.90,-38.63,-3.68,-38.41"
  ["recife"]="-8.18,-35.02,-7.97,-34.87"
  ["campinas"]="-23.05,-47.18,-22.83,-46.97"
  ["florianopolis"]="-27.70,-48.60,-27.49,-48.43"
  ["goiania"]="-16.80,-49.42,-16.59,-49.17"
  ["manaus"]="-3.18,-60.10,-2.97,-59.85"
)

if [[ -z "$CIDADE" ]] || [[ -z "${BBOXES[$CIDADE]:-}" ]]; then
  echo ""
  echo "Erro: cidade não reconhecida ou não informada."
  echo ""
  echo "Cidades disponíveis:"
  printf '  %s\n' "${!BBOXES[@]}" | sort
  echo ""
  echo "Uso: ./prospectar-b2b.sh sao-paulo 1.0"
  exit 1
fi

BBOX="${BBOXES[$CIDADE]}"
TIMESTAMP=$(date '+%Y%m%d_%H%M%S')
OUTPUT="$OUTPUT_DIR/leads_${CIDADE}_${TIMESTAMP}.csv"

echo ""
echo "================================================================"
echo " PROSPECTADOR B2B — $CIDADE"
echo " Grid: $BBOX"
echo " Célula: ${CELL} km"
echo " Queries: $QUERIES"
echo " Saída: $OUTPUT"
echo "================================================================"
echo ""

"$SCRAPER" \
  -input  "$QUERIES" \
  -output "$OUTPUT" \
  -grid-bbox "$BBOX" \
  -grid-cell "$CELL" \
  -lang pt \
  -depth 15 \
  -c 5 \
  -email

echo ""
echo "================================================================"
echo " Concluído! Arquivo gerado: $OUTPUT"
echo " Filtre a coluna 'Qualificação' por PREMIUM ou QUALIFICADO."
echo "================================================================"
