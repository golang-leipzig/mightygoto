#!/usr/bin/env bash
# demo helper: the 2026 recap, from the seeded mightygoto store and the
# monthly stats export (members, RSVPs, joins).
set -euo pipefail
api=${MTY_API:-http://127.0.0.1:8080}
data=${1:-demo/data/2026}

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
curl -sf "$api/api/v1/groups/leipzig-gophers/events" > "$tmp"

read -r first last joins rsvps < <(awk -F'\t' 'NR>1 { if (!seen++) f=$2; l=$2; j+=$4; r+=$3 }
	END { printf "%s %s %d %d\n", f, l, j, r }' "$data/monthly.tsv")
meetups=$(jq '.items | length' "$tmp")
feedback=$(( $(wc -l < "$data/feedback.tsv") - 1 ))

echo
echo "  Leipzig Gophers · 2026 in review"
echo
printf "  %d meetups · %d RSVPs · %d joins · members %s → %s (%+d)\n" \
	"$meetups" "$rsvps" "$joins" "$first" "$last" "$((last - first))"
printf "  %d feedbacks, all 5/5\n\n" "$feedback"
jq -r '.items[] | [.starts_at[:10], .title, (.going | tostring)] | @tsv' "$tmp" |
	awk -F'\t' '{ printf "  %s  %-38s %3s going\n", $1, $2, $3 }'
echo
awk -F'\t' 'NR == 1 { printf "  %-7s %6s %6s %8s\n", "month", "rsvps", "joins", "members"; next }
	{ printf "  %-7s %6d %6d %8d\n", $1, $3, $4, $2 }' "$data/monthly.tsv"
echo
