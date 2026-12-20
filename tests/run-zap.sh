#!/bin/sh
# OWASP ZAP Scan gegen die lokale Testinstanz (Standard: http://127.0.0.1:9918).
#
# Modi:
#   tests/run-zap.sh             unauthentifizierter passiver Baseline-Scan
#   tests/run-zap.sh baseline    unauthentifizierter passiver Baseline-Scan
#   tests/run-zap.sh auth        authentifizierter passiver Baseline-Scan (P1)
#   tests/run-zap.sh full        unauthentifizierter aktiver Full-Scan (nur Loopback!)
#   tests/run-zap.sh auth-full   authentifizierter aktiver Full-Scan (nur Loopback!)
#
# Authentifizierter Modus nutzt ZAP_USER (Standard: admin) und ZAP_PASS
# (Standard: testpass123). Das Sitzungs-Cookie wird per ZAP-Replacer injiziert
# und niemals im Bericht oder in den Metadaten gespeichert. /logout und /demo/reset
# werden vom Spider ausgeschlossen, damit die Sitzung stabil bleibt.
#
# Berichte und Nachweis-Metadaten (*.meta.json inkl. SHA-256, App-Version,
# App-Commit und Schemaversion direkt aus der laufenden Instanz) landen dauerhaft
# in $REPORT_DIR (Standard: ~/physiobase-security-reports/zap).
set -eu

BASE="${BASE:-http://127.0.0.1:9918}"
ARG="${1:-baseline}"
AUTH="false"
ZAP_SCRIPT="zap-baseline.py"
MODE="$ARG"

case "$ARG" in
  baseline)
    ZAP_SCRIPT="zap-baseline.py"
    AUTH="false"
    ;;
  full)
    ZAP_SCRIPT="zap-full-scan.py"
    AUTH="false"
    ;;
  auth)
    ZAP_SCRIPT="zap-baseline.py"
    AUTH="true"
    ;;
  auth-full)
    ZAP_SCRIPT="zap-full-scan.py"
    AUTH="true"
    ;;
  *)
    echo "Verwendung: $0 [baseline|auth|full|auth-full]" >&2
    exit 2
    ;;
esac

# Sicherheitsgurt: niemals gegen Live (:9914) oder öffentliche Demo (:9916) scannen.
case "$BASE" in
  *:9914*|*:9916*|*physio.gpl-nas.de*|*physiobase.gpl-nas.de*)
    echo "ABBRUCH: ZAP darf niemals gegen Live- oder Demo-Instanzen laufen ($BASE)!" >&2
    exit 1
    ;;
esac
if [ "$ZAP_SCRIPT" = "zap-full-scan.py" ]; then
  case "$BASE" in
    http://127.0.0.1:*|http://localhost:*) ;;
    *)
      echo "ABBRUCH: Aktive Full-Scans sind nur gegen Loopback (127.0.0.1/localhost) erlaubt ($BASE)." >&2
      exit 1
      ;;
  esac
fi

if ! curl -sf -m 5 "$BASE/healthz" >/dev/null; then
  echo "Testinstanz antwortet nicht auf $BASE — zuerst starten (siehe tests/instance/):" >&2
  echo "  cd tests/instance && cp .env.example .env  # Hash eintragen" >&2
  echo "  podman-compose up -d" >&2
  exit 1
fi

TMPDIR_WORK=$(mktemp -d)
chmod 700 "$TMPDIR_WORK"
cleanup() {
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT

SESSION_COOKIE=""
APP_VERSION=""
APP_COMMIT="unknown"
SCHEMA_VERSION=0
SCAN_USER=""

ZAP_USER="${ZAP_USER:-admin}"
ZAP_PASS="${ZAP_PASS:-testpass123}"

# Wenn authentifiziert (oder Zugangsdaten funktionieren), fragen wir Version, Commit
# und Schemaversion direkt aus der laufenden Instanz (/api/version) ab.
COOKIE_JAR="$TMPDIR_WORK/cookies.txt"
touch "$COOKIE_JAR"
chmod 600 "$COOKIE_JAR"

if curl -sf -m 10 -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
  -H "Origin: $BASE" -H "Sec-Fetch-Site: same-origin" \
  -d "username=$ZAP_USER" --data-urlencode "password=$ZAP_PASS" \
  -o /dev/null "$BASE/login"; then
  SESSION_COOKIE=$(awk '$6 == "physiobase_session" {print $7}' "$COOKIE_JAR" | tail -1)
fi

if [ "$AUTH" = "true" ] && [ -z "$SESSION_COOKIE" ]; then
  echo "Authentifizierung fehlgeschlagen für Benutzer '$ZAP_USER' auf $BASE/login." >&2
  exit 1
fi

if [ -n "$SESSION_COOKIE" ]; then
  VER_JSON=$(curl -sf -m 5 -H "Cookie: physiobase_session=$SESSION_COOKIE" "$BASE/api/version" 2>/dev/null || true)
  if [ -n "$VER_JSON" ]; then
    APP_VERSION=$(printf '%s' "$VER_JSON" | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')
    APP_COMMIT=$(printf '%s' "$VER_JSON" | sed -n 's/.*"commit":"\([^"]*\)".*/\1/p')
    SCHEMA_VERSION=$(printf '%s' "$VER_JSON" | sed -n 's/.*"schema_version":\([0-9]*\).*/\1/p')
    SCHEMA_VERSION=${SCHEMA_VERSION:-0}
  fi
fi

if [ -z "$APP_VERSION" ]; then
  APP_VERSION=$(curl -s -m 5 "$BASE/login" | sed -n 's/.*PhysioBase \([0-9][0-9.]*\).*/\1/p' | head -1)
fi
APP_VERSION=${APP_VERSION:-unbekannt}
APP_COMMIT=${APP_COMMIT:-unknown}

REPO=$(cd "$(dirname "$0")/.." && pwd)
COMMIT=$(git -C "$REPO" rev-parse --short HEAD 2>/dev/null || echo unbekannt)
COMMIT_MATCH="false"
if [ "$APP_COMMIT" != "unknown" ] && [ "$APP_COMMIT" = "$COMMIT" ]; then
  COMMIT_MATCH="true"
fi

REPORT_DIR="${REPORT_DIR:-$HOME/physiobase-security-reports/zap}"
install -d -m 0700 "$REPORT_DIR" 2>/dev/null || true
# Der ZAP-Container schreibt als uid 1000; das Verzeichnis gehört ihm, nicht allen.
chown 1000:1000 "$REPORT_DIR" 2>/dev/null || true

STARTED=$(date -Iseconds)
STAMP="$(date +%Y%m%d-%H%M%S)-v$APP_VERSION"
BASE_NAME="zap-$MODE-$STAMP"

set -- "$ZAP_SCRIPT" -t "$BASE" -r "$BASE_NAME.html" -J "$BASE_NAME.json" -I

if [ "$AUTH" = "true" ]; then
  SCAN_USER="$ZAP_USER"
  # /logout und /demo/reset ausschließen, damit der Spider die Sitzung nicht beendet.
  ZAP_CONF="-config replacer.full_list(0).description=physio-session"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(0).enabled=true"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(0).matchtype=REQ_HEADER"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(0).matchstr=Cookie"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(0).regex=false"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(0).replacement=physiobase_session=$SESSION_COOKIE"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(1).description=physio-origin"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(1).enabled=true"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(1).matchtype=REQ_HEADER"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(1).matchstr=Origin"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(1).regex=false"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(1).replacement=$BASE"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(2).description=physio-fetch-site"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(2).enabled=true"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(2).matchtype=REQ_HEADER"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(2).matchstr=Sec-Fetch-Site"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(2).regex=false"
  ZAP_CONF="$ZAP_CONF -config replacer.full_list(2).replacement=same-origin"
  ZAP_CONF="$ZAP_CONF -config spider.exclude=.*(/logout|/demo/reset|/admin/benutzer/[0-9]+/abmelden).*"
  set -- "$@" -z "$ZAP_CONF"
fi

ZAP_EXIT=0
podman run --rm --network host \
  --security-opt no-new-privileges \
  -v "$REPORT_DIR:/zap/wrk" \
  docker.io/zaproxy/zap-stable \
  "$@" || ZAP_EXIT=$?

# Exit 1 = Warnungen gefunden (bei -I nicht kritisch), 2 = FAIL-Regeln, >2 = Laufzeitfehler.
if [ "$ZAP_EXIT" -gt 2 ]; then
  echo "ZAP ist mit Status $ZAP_EXIT fehlgeschlagen – kein verwertbarer Nachweis." >&2
  exit "$ZAP_EXIT"
fi

SESSION_VALID_AFTER="false"
if [ "$AUTH" = "true" ]; then
  if curl -sf -m 5 -H "Cookie: physiobase_session=$SESSION_COOKIE" "$BASE/api/version" >/dev/null 2>&1; then
    SESSION_VALID_AFTER="true"
  fi
fi

FINISHED=$(date -Iseconds)
ZAP_VERSION=$(sed -n 's/.*"@version": *"\([^"]*\)".*/\1/p' "$REPORT_DIR/$BASE_NAME.json" 2>/dev/null | head -1)
ZAP_VERSION=${ZAP_VERSION:-unbekannt}

SHA_HTML=$(sha256sum "$REPORT_DIR/$BASE_NAME.html" 2>/dev/null | awk '{print $1}')
SHA_JSON=$(sha256sum "$REPORT_DIR/$BASE_NAME.json" 2>/dev/null | awk '{print $1}')

URLS_SCANNED=0
ALERTS_HIGH=0
ALERTS_MEDIUM=0
ALERTS_LOW=0
ALERTS_INFO=0
if command -v python3 >/dev/null 2>&1 && [ -f "$REPORT_DIR/$BASE_NAME.json" ]; then
  STATS=$(python3 - "$REPORT_DIR/$BASE_NAME.json" <<'PY'
import json, sys
with open(sys.argv[1], "r", encoding="utf-8") as f:
    d = json.load(f)
urls = set()
counts = {"3": 0, "2": 0, "1": 0, "0": 0}
for site in d.get("site", []):
    for a in site.get("alerts", []):
        rc = str(a.get("riskcode", "0"))
        if rc in counts:
            counts[rc] += 1
        for inst in a.get("instances", []):
            if inst.get("uri"):
                urls.add(inst["uri"])
print(f"{len(urls)} {counts['3']} {counts['2']} {counts['1']} {counts['0']}")
PY
)
  set -- $STATS
  URLS_SCANNED="${1:-0}"
  ALERTS_HIGH="${2:-0}"
  ALERTS_MEDIUM="${3:-0}"
  ALERTS_LOW="${4:-0}"
  ALERTS_INFO="${5:-0}"
fi

cat > "$REPORT_DIR/$BASE_NAME.meta.json" <<META
{
  "app_version": "$APP_VERSION",
  "app_commit": "$APP_COMMIT",
  "schema_version": $SCHEMA_VERSION,
  "repo_commit_at_scan": "$COMMIT",
  "commit_matches_repo": $COMMIT_MATCH,
  "target": "$BASE",
  "mode": "$MODE",
  "authenticated": $AUTH,
  "scan_user": "$SCAN_USER",
  "session_valid_after_scan": $SESSION_VALID_AFTER,
  "zap_version": "$ZAP_VERSION",
  "zap_exit_code": $ZAP_EXIT,
  "started": "$STARTED",
  "finished": "$FINISHED",
  "urls_scanned": $URLS_SCANNED,
  "alerts": {
    "high": $ALERTS_HIGH,
    "medium": $ALERTS_MEDIUM,
    "low": $ALERTS_LOW,
    "info": $ALERTS_INFO
  },
  "artifacts": {
    "html": {
      "file": "$BASE_NAME.html",
      "sha256": "${SHA_HTML:-}"
    },
    "json": {
      "file": "$BASE_NAME.json",
      "sha256": "${SHA_JSON:-}"
    }
  }
}
META

echo
echo "Bericht:   $REPORT_DIR/$BASE_NAME.html"
echo "Rohdaten:  $REPORT_DIR/$BASE_NAME.json"
echo "Metadaten: $REPORT_DIR/$BASE_NAME.meta.json"
echo "App:       v$APP_VERSION (Commit: $APP_COMMIT, Schema: $SCHEMA_VERSION, Repo-Match: $COMMIT_MATCH)"
echo "Scan:      Modus=$MODE Auth=$AUTH SitzungDanach=$SESSION_VALID_AFTER URLs=$URLS_SCANNED High=$ALERTS_HIGH Med=$ALERTS_MEDIUM Low=$ALERTS_LOW Info=$ALERTS_INFO"
