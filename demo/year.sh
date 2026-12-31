#!/usr/bin/env bash
# demo helper: the 2026 recap, from the seeded mightygoto store and the
# monthly stats export (members, RSVPs, joins).
#
# usage: year.sh [--no-color] [DATA_DIR]
set -euo pipefail

color=1
if [ "${1:-}" = "--no-color" ]; then
	color=0
	shift
fi
api=${MTY_API:-http://127.0.0.1:8080}
data=${1:-demo/data/2026}

if [ "$color" = 1 ] && [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
	b=$'\e[1m' d=$'\e[2m' c=$'\e[36m' r=$'\e[0m'
else
	b= d= c= r=
fi

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
curl -sf "$api/api/v1/groups/leipzig-gophers/events" > "$tmp"

read -r first last joins rsvps < <(awk -F'\t' 'NR>1 { if (!seen++) f=$2; l=$2; j+=$4; r+=$3 }
	END { printf "%s %s %d %d\n", f, l, j, r }' "$data/monthly.tsv")
meetups=$(jq '.items | length' "$tmp")
feedback=$(( $(wc -l < "$data/feedback.tsv") - 1 ))

echo
printf "  %sLeipzig Gophers · 2026 in review%s\n\n" "$b" "$r"
printf "  %s%d meetups%s · %d RSVPs · %d joins · members %s%s → %s (%+d)%s\n" \
	"$b" "$meetups" "$r" "$rsvps" "$joins" "$b" "$first" "$last" "$((last - first))" "$r"
printf "  %s%d feedbacks, all 5/5%s\n\n" "$d" "$feedback" "$r"
jq -r '.items[] | [.starts_at[:10], .title, (.going | tostring)] | @tsv' "$tmp" |
	awk -F'\t' -v d="$d" -v c="$c" -v r="$r" \
		'{ printf "  %s%s%s  %-38s %s%3s going%s\n", d, $1, r, $2, c, $3, r }'
echo
awk -F'\t' -v d="$d" -v r="$r" \
	'NR == 1 { printf "  %s%-7s %6s %6s %8s%s\n", d, "month", "rsvps", "joins", "members", r; next }
	 { printf "  %s%s%s %6d %6d %8d\n", d, $1, r, $3, $4, $2 }' "$data/monthly.tsv"
echo
