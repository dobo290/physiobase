#!/bin/sh
# OWASP ZAP Baseline-Scan gegen die lokale Testinstanz (127.0.0.1:9918).
#
# Baseline = ausschließlich passiv: spidern, Header, Cookies, CSP, Info-Leaks.
# Für aktive Angriffe den Aufruf auf "full" stellen – aber nur, wenn die Instanz
# NICHT öffentlich erreichbar ist.
#
# Aufruf: tests/run-zap.sh [full]
#
# Die Berichte landen dauerhaft im Verzeichnis $REPORT_DIR (Standard:
# ~/physiobase-security-reports/zap). Nicht in /tmp: dort wären sie nach einem
# Neustart weg und als Nachweis wertlos. Zu jedem Lauf
# wird eine meta.json geschrieben, die die gescannte App-Version und den
# Git-Commit festhält – ohne diese Angaben ist ein Bericht später nicht mehr
# eindeutig zuzuordnen.
set -eu
BASE="${BASE:-http://127.0.0.1:9918}"
MODE="baseline"
[ "${1:-}" = "full" ] && MODE="full"

if ! curl -sf -m 5 "$BASE/healthz" >/dev/null; then
  echo "Testinstanz antwortet nicht auf $BASE — zuerst starten (siehe tests/instance/):" >&2
  echo "  cd tests/instance && cp .env.example .env  # Hash eintragen" >&2
  echo "  podman-compose up -d" >&2
  exit 1
fi

# Version der laufenden Instanz aus der Anmeldeseite lesen.
APP_VERSION=$(curl -s -m 5 "$BASE/login" | sed -n 's/.*PhysioBase \(0\.[0-9.]*\).*/\1/p' | head -1)
APP_VERSION=${APP_VERSION:-unbekannt}
REPO=$(cd "$(dirname "$0")/.." && pwd)
COMMIT=$(git -C "$REPO" rev-parse --short HEAD 2>/dev/null || echo unbekannt)

REPORT_DIR="${REPORT_DIR:-$HOME/physiobase-security-reports/zap}"
install -d -m 0777 "$REPORT_DIR"
STAMP="$(date +%Y%m%d-%H%M%S)-v$APP_VERSION"
BASE_NAME="zap-$MODE-$STAMP"

podman run --rm --network host \
  --security-opt no-new-privileges \
  -v "$REPORT_DIR:/zap/wrk" \
  docker.io/zaproxy/zap-stable \
  "zap-$MODE.py" -t "$BASE" -r "$BASE_NAME.html" -J "$BASE_NAME.json" -I || true

# ZAP-Version aus dem erzeugten Bericht lesen (zuverlässiger als -version).
ZAP_VERSION=$(sed -n 's/.*"@version": *"\([^"]*\)".*/\1/p' "$REPORT_DIR/$BASE_NAME.json" 2>/dev/null | head -1)
ZAP_VERSION=${ZAP_VERSION:-unbekannt}

cat > "$REPORT_DIR/$BASE_NAME.meta.json" <<META
{
  "app_version": "$APP_VERSION",
  "git_commit": "$COMMIT",
  "target": "$BASE",
  "mode": "$MODE",
  "zap_version": "$ZAP_VERSION",
  "started": "$(date -Iseconds)"
}
META

echo
echo "Bericht:  $REPORT_DIR/$BASE_NAME.html"
echo "Rohdaten: $REPORT_DIR/$BASE_NAME.json"
echo "Metadaten: $REPORT_DIR/$BASE_NAME.meta.json"
