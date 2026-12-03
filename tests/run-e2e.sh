#!/bin/sh
# Browser-End-to-End-Tests gegen die lokale Testinstanz (127.0.0.1:9918).
# Aufruf: /nas/Code/physiobase/tests/run-e2e.sh
# Voraussetzung: podman-compose up -d in /nvme/container/physio-test
set -eu
BASE="http://127.0.0.1:9918"
if ! curl -sf -m 5 "$BASE/healthz" >/dev/null; then
  echo "Testinstanz antwortet nicht auf $BASE — zuerst starten:" >&2
  echo "  cd /nvme/container/physio-test && podman-compose up -d" >&2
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
