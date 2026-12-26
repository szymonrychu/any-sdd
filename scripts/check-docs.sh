#!/usr/bin/env bash
# Documentation rules: README.md follows the template, docs/README.md has one
# numbered simple-to-complex path, no unsupported claims. ANY_DOCS_DENYLIST may
# name a file (kept outside this public repository) of words that must not
# appear, one per line. Usage: scripts/check-docs.sh
set -euo pipefail
cd "$(dirname "$0")/.."
fail=0
bad() { echo "docs: $*" >&2; fail=1; }

# README template.
[ "$(wc -l <README.md)" -le 150 ] || bad "README.md is longer than 150 lines"
want='What you get|Quick start|When not to use it|Documentation|Other any projects|Development|License'
got=$(sed -n 's/^## //p' README.md | paste -sd'|' -)
[ "$got" = "Why|$want" ] || bad "README.md sections are '$got', want 'Why|$want'"
sed '/^## What you get/q' README.md | grep -qx '```mermaid' || bad "README.md has no diagram before 'What you get'"

# The numbered path: each page builds only on earlier steps and adds one idea.
mapfile -t steps < <(sed -nE 's/^[0-9]+\. \[[^]]*\]\(([^)]+)\).*/docs\/\1/p' docs/README.md)
[ "${#steps[@]}" -gt 0 ] || bad "docs/README.md has no numbered path"
earlier=()
for s in "${steps[@]}"; do
  grep -q '^New here: ' "$s" || bad "$s has no 'New here:' line"
  on=$(grep -m1 '^Builds on: ' "$s" || true)
  if [ "${#earlier[@]}" -eq 0 ]; then
    [ "$on" = "Builds on: nothing" ] || bad "$s is step 1 and must say 'Builds on: nothing'"
  else
    links=$(grep -oE '\]\([^)]+\)' <<<"$on" | sed -E 's/^\]\(|\)$//g' || true)
    [ -n "$links" ] || bad "$s does not link the step it builds on"
    for l in $links; do
      t=$(realpath -m --relative-to=. "$(dirname "$s")/$l")
      printf '%s\n' "${earlier[@]}" | grep -qxF "$t" || bad "$s builds on $t, not an earlier step"
    done
  fi
  earlier+=("$s")
done

# Every quickstart, guide and example is on the path or under Further.
listed=$(grep -oE '\]\([^)#]+' docs/README.md | sed 's/^](//' | while read -r l; do realpath -m --relative-to=. "docs/$l"; done)
for f in docs/quickstart/*.md docs/guides/*.md examples/*; do
  grep -qxF "$f" <<<"$listed" || bad "docs/README.md does not list $f"
done

# The first example: at most 5 commands, and the README shows the same ones.
block() { awk -v open="$2" '$0 == open {on++; next} /^```$/ {if (on) exit} on' "$1"; }
if [ "${#steps[@]}" -gt 0 ]; then
  first=$(block "${steps[0]}" '```sh ci')
  [ "$(grep -cvE '^\s*(#|$)' <<<"$first")" -le 5 ] || bad "step 1 has more than 5 commands"
  [ -n "$first" ] || bad "step 1 has no 'sh ci' block"
  [ "$(block README.md '```sh')" = "$first" ] || bad "README.md quick start differs from ${steps[0]}"
fi

# Claims that nothing supports today.
if grep -niwE 'stable|production[- ]ready|secure by default' README.md docs/README.md docs/running/README.md >&2; then
  bad "unsupported claim in a README"
fi

if [ -n "${ANY_DOCS_DENYLIST:-}" ]; then
  [ -s "$ANY_DOCS_DENYLIST" ] || bad "ANY_DOCS_DENYLIST is empty or missing"
  if grep -rniF -f "$ANY_DOCS_DENYLIST" README.md docs examples >&2; then bad "a denied word is in the docs"; fi
else
  echo "check-docs: ANY_DOCS_DENYLIST not set, word search skipped" >&2
fi

[ "$fail" = 0 ] && echo "check-docs ok" >&2
exit "$fail"
