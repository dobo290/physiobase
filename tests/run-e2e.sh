#!/bin/sh
# Browser-End-to-End-Tests gegen die lokale Testinstanz.
# Ziel: PHYSIOBASE_TEST_URL oder http://127.0.0.1:$INSTANCE_PORT (Standard 9918).
# Aufruf: tests/run-e2e.sh
# Voraussetzung: Testinstanz läuft (siehe tests/instance/)
set -eu
BASE="${PHYSIOBASE_TEST_URL:-http://127.0.0.1:${INSTANCE_PORT:-9918}}"
if ! curl -sf -m 5 "$BASE/healthz" >/dev/null; then
  echo "Testinstanz antwortet nicht auf $BASE — zuerst starten (siehe tests/instance/):" >&2
  echo "  cd tests/instance && cp .env.example .env  # Hash eintragen" >&2
  echo "  podman-compose up -d" >&2
  exit 1
fi
cd "$(dirname "$0")/e2e"
exec podman run --rm \
  --network host \
  --security-opt no-new-privileges \
  -v "$PWD:/work" -w /work \
  -e CI=1 \
  -e PHYSIOBASE_TEST_URL="$BASE" \
  mcr.microsoft.com/playwright:v1.56.0-noble \
  sh -c 'npm install --no-audit --no-fund --silent && npx playwright test'
