#!/bin/sh
# OWASP ZAP Baseline-Scan gegen die lokale Testinstanz (127.0.0.1:9918).
# Baseline = ausschließlich passiv: spidern, Header, Cookies, CSP, Info-Leaks.
# Für aktive Angriffe (Full Scan) den Aufruf auf -full umstellen – aber nur,
# wenn die Instanz NICHT öffentlich erreichbar ist.
#
# Aufruf: /nas/Code/physiobase/tests/run-zap.sh [full]
set -eu
BASE="http://127.0.0.1:9918"
MODE="baseline"
[ "${1:-}" = "full" ] && MODE="full"

if ! curl -sf -m 5 "$BASE/healthz" >/dev/null; then
  echo "Testinstanz antwortet nicht auf $BASE — zuerst starten:" >&2
  echo "  cd /nvme/container/physio-test && podman-compose up -d" >&2
  exit 1
fi

REPORT_DIR="${REPORT_DIR:-/tmp/zap-reports}"
install -d -m 0777 "$REPORT_DIR"
STAMP=$(date +%Y%m%d-%H%M%S)

podman run --rm --network host \
  --security-opt no-new-privileges \
  -v "$REPORT_DIR:/zap/wrk" \
  docker.io/zaproxy/zap-stable \
  "zap-$MODE.py" -t "$BASE" -r "zap-$MODE-$STAMP.html" -J "zap-$MODE-$STAMP.json" -I

echo
echo "Bericht: $REPORT_DIR/zap-$MODE-$STAMP.html"
