# Basis-Images per Digest gepinnt (reproduzierbar, unveraenderlich).
FROM mirror.gcr.io/library/golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG GIT_COMMIT=unknown
# -buildvcs=false und -buildid= machen den Build unabhaengig von .git und
# wiederholbar (gleicher Input + gleicher Commit -> gleiches Binary).
RUN go vet ./... \
 && CGO_ENABLED=0 GOFLAGS=-buildvcs=false go build -trimpath \
      -ldflags="-s -w -buildid= -X forge.gpl-nas.de/physiobase/internal/version.Commit=${GIT_COMMIT}" \
      -o /physiobase ./cmd/physiobase

# Laufzeit: Alpine + statisches Binary. Templates/CSS und die Zeitzonendaten
# stecken im Binary (time/tzdata), deshalb kein apk und kein Netzwerk im Build.
FROM mirror.gcr.io/library/alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
COPY --from=build /physiobase /usr/local/bin/physiobase
ENV PHYSIOBASE_DATA_DIR=/data PHYSIOBASE_PORT=8080 TZ=Europe/Berlin
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["physiobase", "healthcheck"]
ENV PUID=0 PGID=0
# exec-Form: App ist PID 1 und bekommt SIGTERM direkt (sauberes Herunterfahren, WAL-Checkpoint)
ENTRYPOINT ["/usr/local/bin/physiobase"]
