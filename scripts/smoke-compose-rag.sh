#!/usr/bin/env bash
# Compose smoke test of examples/with-any-rag: bring both services up on fresh
# volumes, create one spec in any-sdd, wait for the worker to push it and find
# it with an any-rag search. ANY_SDD_IMAGE and ANY_RAG_IMAGE pick the images;
# COMPOSE_FILE may add overrides. Usage: scripts/smoke-compose-rag.sh
set -euo pipefail

dir=$(cd "$(dirname "$0")/../examples/with-any-rag" && pwd)
export COMPOSE_PROJECT_NAME=${COMPOSE_PROJECT_NAME:-any-sdd-rag-smoke}
dc() { docker compose --project-directory "$dir" "$@"; }
cleanup() {
  rc=$?
  [ "$rc" = 0 ] || { dc ps -a; dc logs --no-color 2>&1 | tail -n 80; } || true
  dc down -v --remove-orphans >/dev/null 2>&1 || true
  exit "$rc"
}
trap cleanup EXIT

dc down -v --remove-orphans >/dev/null 2>&1 || true
dc up -d --quiet-pull

sdd=http://127.0.0.1:8080
rag=http://127.0.0.1:8081
wait_ready() {
  for _ in $(seq 1 90); do
    curl -fsS "$1/readyz" >/dev/null 2>&1 && return 0
    sleep 1
  done
  echo "$1 not ready" >&2
  return 1
}
wait_ready "$rag"
wait_ready "$sdd"

curl -fsS -X POST "$sdd/api/v1/specs" -H 'Content-Type: application/json' \
  -d '{"name":"compose-smoke","title":"Compose smoke spec","labels":[]}' >/dev/null

# The worker pushes every rag.interval (30s) after a 10s settle window, and
# any-rag embeds asynchronously, so allow a few passes.
query='{"query":"Compose smoke spec","collections":["sdd"],"limit":5}'
for _ in $(seq 1 60); do
  if curl -fsS -X POST "$rag/api/v1/search" -H 'Content-Type: application/json' -d "$query" |
    grep -q '"path":"specs/compose-smoke/'; then
    echo "compose smoke ok: spec pushed and found by search"
    exit 0
  fi
  sleep 3
done
echo "spec not found in any-rag search" >&2
exit 1
