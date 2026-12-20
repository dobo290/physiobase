# Basis-Images per Digest gepinnt (reproduzierbar, unveraenderlich).
FROM mirror.gcr.io/library/golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build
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
FROM mirror.gcr.io/library/alpine:3.25@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc
COPY --from=build /physiobase /usr/local/bin/physiobase
ENV PHYSIOBASE_DATA_DIR=/data PHYSIOBASE_PORT=8080 TZ=Europe/Berlin
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["physiobase", "healthcheck"]
ENV PUID=0 PGID=0
# exec-Form: App ist PID 1 und bekommt SIGTERM direkt (sauberes Herunterfahren, WAL-Checkpoint)
ENTRYPOINT ["/usr/local/bin/physiobase"]
