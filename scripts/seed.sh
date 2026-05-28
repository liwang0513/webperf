#!/usr/bin/env sh
set -eu

API="${API:-http://localhost:8000}"
SITE="${SITE:-acme}"
PAGES="/ /pricing /checkout /docs /blog/platform"

i=0
for page in $PAGES; do
  i=$((i + 1))
  lcp=$((900 + i * 310))
  curl -fsS -X POST "$API/events" \
    -H "Content-Type: application/json" \
    -d "{\"site_id\":\"$SITE\",\"page_url\":\"$page\",\"lcp_ms\":$lcp,\"timestamp\":\"$(date -u +"%Y-%m-%dT%H:%M:%SZ")\",\"session_id\":\"seed-$i-$(date +%s)\"}" >/dev/null
done

echo "seeded events for site $SITE"

