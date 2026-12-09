#!/usr/bin/env bash
# Every any-sdd config under examples/ must pass `config validate`.
# Usage: scripts/check-examples.sh <any-sdd binary>
set -euo pipefail
bin=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
cd "$(git rev-parse --show-toplevel)/examples"
HOME=$(mktemp -d)
ANY_SDD_UI_SESSION_KEY=$(printf "x%.0s" {1..32})
export HOME ANY_SDD_UI_SESSION_KEY
for f in local-cli/.any-sdd/config.yaml mcp-stdio/.any-sdd/config.yaml service/config.yaml oidc/config.yaml with-any-rag/any-sdd.yaml; do
  echo "== $f" >&2
  (cd "$(dirname "$f")" && "$bin" config validate --config "$(basename "$f")")
done
