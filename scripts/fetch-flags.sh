#!/usr/bin/env bash
# Download the self-hosted country flag SVGs (lipis/flag-icons, MIT,
# https://github.com/lipis/flag-icons) for every ISO 3166-1 alpha-2
# code the studio registries know (core + studio lists), into
# studio/src/studio/ui/flags/<cc>.svg. Run this script and commit
# the generated files; the studio serves them locally (no CDN).
# Codes without an upstream file are skipped and reported.
set -euo pipefail
cd "$(dirname "$0")/.."

OUT="studio/src/studio/ui/flags"
mkdir -p "$OUT"

# Keep in sync with internal/core/fields/countries.go.
CODES="AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW"

BASE="https://cdn.jsdelivr.net/gh/lipis/flag-icons@main/flags/4x3"
missing=""
count=0
for code in $CODES; do
  lower=$(echo "$code" | tr '[:upper:]' '[:lower:]')
  if curl -fsSL -o "$OUT/$lower.svg" "$BASE/$lower.svg" 2>/dev/null; then
    count=$((count + 1))
  else
    missing="$missing $code"
    rm -f "$OUT/$lower.svg"
  fi
done
echo "flags: $count downloaded to $OUT"
if [ -n "$missing" ]; then
  echo "missing upstream (skipped):$missing"
fi
du -sh "$OUT" | cut -f1
