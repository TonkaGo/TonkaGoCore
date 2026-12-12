#!/usr/bin/env bash
# Download the self-hosted flag SVGs (lipis/flag-icons, MIT,
# https://github.com/lipis/flag-icons) for the FULL upstream set —
# all 278 codes of country.json (249 ISO + organisations and
# subdivisions like gb-eng, pt-20, eu, xk) — into both serving
# locations so LanguagePicker and CountryPicker always resolve a
# crest:
#   studio/src/studio/ui/flags/<code>.svg   (bundled import)
#   studio/public/flags/<code>.svg         (served at /admin/flags/)
# Run this script and commit the generated files; the studio
# serves them locally (no CDN). Codes without an upstream file
# are skipped and reported.
#
# The code list mirrors lipis/flag-icons country.json (keep in
# sync when upstream adds codes; regenerate from the JSON with:
#   jq -r '.[].code' country.json | tr '\n' ' ')
set -euo pipefail
cd "$(dirname "$0")/.."

OUTS=("studio/src/studio/ui/flags" "studio/public/flags")
for out in "${OUTS[@]}"; do
  mkdir -p "$out"
done

CODES="af ad afu ax al dz as ao ai aq ag ar am aw sh-ac asean au at az pt-20 bs bh bd bb es-pv by be bz bj bm bt bo bq-bo bq ba bw bv br io bn bg bf bi cv kh cm ca ic es-ct ky cf cefta td cl cn cx cp cc co km ck cr hr cu cw cy cz ci cd dk dg dj dm do eac ec eg sv gb-eng gq er ee sz et eu fk fo fm fj fi fr gf pf tf ga es-ga gm ge de gh gi gr gl gd gp gu gt gg gn gw gy ht hm va hn hk hu is in id ir iq ie im il it jm jp je jo kz ke ki xk iq-kr kw kg la lv arab lb ls lr ly li lt lu mo mg pt-30 mw my mv ml mt mh mq mr mu yt mx md mc mn me ms ma mz mm na nr np nl nc nz ni ne ng nu nf nato kp mk gb-nir mp no om pc pk pw pa pg py pe ph pn pl pt pr qa cg ro ru rw re bl sh-hl sh kn lc mf pm vc ws sm st sa gb-sct sn rs sc sl sg bq-se sx sk si sb so za gs kr ss es lk ps sd sr sj se ch sy tw tj tz th tl tg tk to tt sh-ta tn tm tc tv tr ug ua ae gb un um us xx uy uz vu ve vn vg vi gb-wls wf eh ye zm zw"

BASE="https://cdn.jsdelivr.net/gh/lipis/flag-icons@main/flags/4x3"
missing=""
count=0
for code in $CODES; do
  ok=1
  for out in "${OUTS[@]}"; do
    if ! curl -fsSL -o "$out/$code.svg" "$BASE/$code.svg" 2>/dev/null; then
      ok=0
    fi
  done
  if [ "$ok" = "1" ]; then
    count=$((count + 1))
  else
    missing="$missing $code"
    for out in "${OUTS[@]}"; do
      rm -f "$out/$code.svg"
    done
  fi
done
echo "flags: $count downloaded to ${OUTS[*]}"
if [ -n "$missing" ]; then
  echo "missing upstream (skipped):$missing"
fi
for out in "${OUTS[@]}"; do
  du -sh "$out" | cut -f1
done
