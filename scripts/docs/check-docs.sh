#!/usr/bin/env bash
# Baseline documentation checks: relative links, required standards, contract JSON.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
FAIL=0

REQUIRED_STANDARDS=(
  "naming-conventions.md"
  "language-conventions.md"
  "testing-standards.md"
  "development-loop.md"
  "go-engineering.md"
  "python-engineering.md"
)

for name in "${REQUIRED_STANDARDS[@]}"; do
  if [[ ! -f "$ROOT/docs/standards/$name" ]]; then
    echo "ERROR: missing required standards file: docs/standards/$name"
    FAIL=1
  fi
done

while IFS= read -r file; do
  line_no=0
  in_fence=0
  while IFS= read -r line || [[ -n "$line" ]]; do
    line_no=$((line_no + 1))
    # Skip fenced code blocks to avoid checking example markdown.
    if [[ "$line" =~ ^[[:space:]]*(\`\`\`|~~~) ]]; then
      if [[ "$in_fence" -eq 0 ]]; then in_fence=1; else in_fence=0; fi
      continue
    fi
    if [[ "$in_fence" -eq 1 ]]; then
      continue
    fi
    while IFS= read -r match; do
      [[ -z "$match" ]] && continue
      target="${match#*](}"
      target="${target%)}"
      target="${target%% *}"
      target="${target#<}"
      target="${target%>}"
      case "$target" in
        http://*|https://*|mailto:*|'#'*|'') continue ;;
      esac
      path="${target%%#*}"
      path="${path%%\?*}"
      if [[ "$path" == /* ]]; then
        resolved="$ROOT$path"
      else
        resolved="$(cd "$(dirname "$file")" && pwd)/$path"
      fi
      if [[ ! -e "$resolved" ]]; then
        echo "ERROR: ${file#"$ROOT"/}:$line_no: broken relative link '$target'"
        FAIL=1
      fi
    done < <(printf '%s\n' "$line" | grep -oE '!?\[[^]]*\]\([^)]+\)' || true)
  done < "$file"
done < <(find "$ROOT" -name '*.md' -not -path '*/.venv/*' -not -path '*/.git/*' | sort)

for json_file in "$ROOT"/contracts/*.json; do
  [[ -e "$json_file" ]] || continue
  if ! python3 -m json.tool "$json_file" >/dev/null 2>&1; then
    echo "ERROR: invalid JSON: ${json_file#"$ROOT"/}"
    FAIL=1
  fi
done

if [[ "$FAIL" -ne 0 ]]; then
  echo "docs-check: FAILED"
  exit 1
fi

echo "docs-check: OK"
