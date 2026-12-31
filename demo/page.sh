#!/usr/bin/env bash
# demo helper: print a rendered page as plain text
set -euo pipefail
python3 - "$1" <<'PY'
import html, re, sys
t = open(sys.argv[1], encoding="utf-8").read()
t = re.sub(r"(?s)<(script|style)\b.*?</\1>", "", t)
t = html.unescape(re.sub(r"<[^>]+>", "", t))
print("\n".join(l.strip() for l in t.splitlines() if l.strip()))
PY
