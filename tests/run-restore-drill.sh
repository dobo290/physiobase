#!/bin/sh
# Praktischer Backup- und Wiederherstellungs-Test (Restore-Drill, P1).
#
# Aufruf:
#   tests/run-restore-drill.sh <backup.db>         prüft eine bestehende Backup-Datei
#   tests/run-restore-drill.sh                     erstellt ein Backup auf der Testinstanz
#                                                  (127.0.0.1:9918), lädt es herunter und
#                                                  prüft die Wiederherstellung isoliert.
#
# Schreibt einen dauerhaften, SHA-256-verifizierten Nachweisbericht nach
# $REPORT_DIR/restore-drill-*.meta.json (Standard: ~/physiobase-security-reports/restore).
# Berührt niemals die Live-Datenbank!
set -eu

REPO=$(cd "$(dirname "$0")/.." && pwd)
BASE="${BASE:-http://127.0.0.1:9918}"
DRILL_USER="${DRILL_USER:-admin}"
DRILL_PASS="${DRILL_PASS:-testpass123}"
REPORT_DIR="${REPORT_DIR:-$HOME/physiobase-security-reports/restore}"
GO_IMAGE="${GO_IMAGE:-golang:1.27.5}"
BIN="${PHYSIOBASE_BIN:-}"

install -d -m 0700 "$REPORT_DIR"

TMPDIR_WORK=$(mktemp -d)
chmod 700 "$TMPDIR_WORK"
cleanup() {
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT

BACKUP_SRC="${1:-}"
SOURCE_KIND="file"
APP_VERSION="unbekannt"
APP_COMMIT="unknown"
SCHEMA_VERSION=0

if [ -z "$BACKUP_SRC" ]; then
  case "$BASE" in
    *:9914*|*:9916*|*physio.gpl-nas.de*|*physiobase.gpl-nas.de*)
      echo "ABBRUCH: Der automatische Instanz-Drill läuft nur gegen die Testinstanz ($BASE)!" >&2
      exit 1
      ;;
  esac
  if ! curl -sf -m 5 "$BASE/healthz" >/dev/null; then
    echo "Testinstanz antwortet nicht auf $BASE." >&2
    exit 1
  fi
  SOURCE_KIND="test-instance"
  COOKIE_JAR="$TMPDIR_WORK/cookies.txt"
  touch "$COOKIE_JAR"
  chmod 600 "$COOKIE_JAR"
  curl -sf -m 10 -c "$COOKIE_JAR" \
    -H "Origin: $BASE" -H "Sec-Fetch-Site: same-origin" \
    -d "username=$DRILL_USER" --data-urlencode "password=$DRILL_PASS" \
    -o /dev/null "$BASE/login"
  SESSION_COOKIE=$(awk '$6 == "physiobase_session" {print $7}' "$COOKIE_JAR" | tail -1)
  if [ -z "$SESSION_COOKIE" ]; then
    echo "Anmeldung auf $BASE fehlgeschlagen." >&2
    exit 1
  fi

  VER_JSON=$(curl -sf -m 5 -H "Cookie: physiobase_session=$SESSION_COOKIE" "$BASE/api/version" 2>/dev/null || true)
  if [ -n "$VER_JSON" ]; then
    APP_VERSION=$(printf '%s' "$VER_JSON" | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')
    APP_COMMIT=$(printf '%s' "$VER_JSON" | sed -n 's/.*"commit":"\([^"]*\)".*/\1/p')
    SCHEMA_VERSION=$(printf '%s' "$VER_JSON" | sed -n 's/.*"schema_version":\([0-9]*\).*/\1/p')
  fi

  # Neues Backup über die Admin-UI auslösen und den erzeugten Dateinamen lesen.
  LOC=$(curl -s -m 15 -H "Cookie: physiobase_session=$SESSION_COOKIE" -H "Origin: $BASE" -H "Sec-Fetch-Site: same-origin" -X POST \
    -D - -o /dev/null "$BASE/admin/backup" | tr -d '\r' | sed -n 's/^[Ll]ocation: *//p' | head -1)
  BFILE=$(printf '%s' "$LOC" | sed -n 's/.*erstellt=\([^&]*\).*/\1/p')
  if [ -z "$BFILE" ]; then
    echo "Konnte kein Backup auf $BASE erstellen (Location: $LOC)." >&2
    exit 1
  fi
  BACKUP_SRC="$TMPDIR_WORK/$BFILE"
  curl -sf -m 15 -H "Cookie: physiobase_session=$SESSION_COOKIE" -o "$BACKUP_SRC" "$BASE/admin/backup/$BFILE"
  chmod 600 "$BACKUP_SRC"
fi

if [ ! -f "$BACKUP_SRC" ]; then
  echo "Backup-Datei nicht gefunden: $BACKUP_SRC" >&2
  exit 1
fi

COMMIT=$(git -C "$REPO" rev-parse --short HEAD 2>/dev/null || echo unbekannt)
STARTED=$(date -Iseconds)

# Kopie ins Arbeitsverzeichnis für den isolierten Restore-Check.
WORK_DB="$TMPDIR_WORK/$(basename "$BACKUP_SRC")"
if [ "$BACKUP_SRC" != "$WORK_DB" ]; then
  cp "$BACKUP_SRC" "$WORK_DB"
  chmod 600 "$WORK_DB"
fi

if [ -n "$BIN" ] && [ -x "$BIN" ]; then
  DRILL_JSON=$("$BIN" restore-check "$WORK_DB" --json)
else
  # Im Go-Container aus dem lokalen Repo ausführen (wie make test/check).
  DRILL_JSON=$(podman run --rm \
    -v "$REPO:/src:ro" \
    -v "$TMPDIR_WORK:/work:ro" \
    -v "${HOME}/.cache/physiobase-go:/go" \
    -w /src \
    -e GOFLAGS=-buildvcs=false -e GOCACHE=/go/build -e GOPATH=/go \
    "$GO_IMAGE" \
    go run -ldflags="-X forge.gpl-nas.de/physiobase/internal/version.Commit=$COMMIT" \
      ./cmd/physiobase restore-check "/work/$(basename "$WORK_DB")" --json)
fi

if [ "$APP_VERSION" = "unbekannt" ]; then
  APP_VERSION=$(printf '%s' "$DRILL_JSON" | sed -n 's/.*"app_version": *"\([^"]*\)".*/\1/p' | head -1)
  APP_COMMIT=$(printf '%s' "$DRILL_JSON" | sed -n 's/.*"app_commit": *"\([^"]*\)".*/\1/p' | head -1)
  SCHEMA_VERSION=$(printf '%s' "$DRILL_JSON" | sed -n 's/.*"schema_version": *\([0-9]*\).*/\1/p' | head -1)
fi

FINISHED=$(date -Iseconds)
STAMP="$(date +%Y%m%d-%H%M%S)-v${APP_VERSION:-unbekannt}"
OUT_FILE="$REPORT_DIR/restore-drill-$STAMP.meta.json"

cat > "$OUT_FILE" <<META
{
  "kind": "restore-drill",
  "source_kind": "$SOURCE_KIND",
  "source_file": "$(basename "$BACKUP_SRC")",
  "repo_commit_at_drill": "$COMMIT",
  "started": "$STARTED",
  "finished": "$FINISHED",
  "result": $DRILL_JSON
}
META
chmod 600 "$OUT_FILE"

echo "Restore-Drill bestanden!"
echo "Nachweis: $OUT_FILE"
echo "$DRILL_JSON"
