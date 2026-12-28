# Installation

### First admin

On a fresh non-demo database leave both bootstrap fields blank in `.env`.
Keep access private until setup is complete. Start the service, read the
one-time code with `podman logs physiobase` or supply a unique random
`PHYSIOBASE_SETUP_TOKEN` (24–256 bytes) before starting. Protect the logs.
Open `/login` over loopback or HTTPS, choose a language, enter the code and
create the first password admin. Sign in normally and configure MFA. Remove
any configured setup token from the deployment environment afterwards.

For unattended installs set **both** `PHYSIOBASE_USERNAME` and
`PHYSIOBASE_PASSWORD_HASH` instead (generate the bcrypt hash by piping the
password into `physiobase hash-password`). Existing accounts are not changed.

### Ready-made image

A public image is built by CI and hosted in the repository's registry:

```sh
podman pull forge.gpl-nas.de/physiobase:latest
```

Then use the image directly (no local build needed). Obtain `.env.example` from the repository before running these commands. For a local evaluation, bind the port to loopback:

```sh
cp .env.example .env
podman run -d --name physiobase -p 127.0.0.1:8080:8080 \
    -v ./data:/data --env-file .env \
    forge.gpl-nas.de/physiobase:latest
```

### Podman Compose deployment (recommended)

For a permanent installation, use `podman-compose`. Create the directory structure
and a `podman-compose.yml` next to your `.env`:

```sh
mkdir -p /srv/physiobase/data
cd /srv/physiobase
cp /path/to/.env.example .env
```

`podman-compose.yml`:

```yaml
services:
  physiobase:
    image: forge.gpl-nas.de/physiobase:v0.32.0   # pin a release tag, not :latest
    container_name: physiobase
    env_file:
      - .env
    environment:
      - PHYSIOBASE_PORT=8080
      - PHYSIOBASE_DATA_DIR=/data
      - PHYSIOBASE_PRACTICE_NAME=PhysioBase
      - TZ=Europe/Berlin
      # Uncomment when running behind an HTTPS proxy:
      # - PHYSIOBASE_BASE_URL=https://physio.example.com
      # - PHYSIOBASE_PUBLIC_URL=https://physio.example.com
      - PHYSIOBASE_BACKUP_KEEP=14
    volumes:
      # Database, media and documents – back this up
      - ./data:/data
      - /etc/localtime:/etc/localtime:ro
    ports:
      # Bind to loopback and let a reverse proxy handle TLS
      - 127.0.0.1:8080:8080
    healthcheck:
      test: ["CMD", "physiobase", "healthcheck"]
      interval: 30s
      timeout: 5s
      start_period: 20s
      retries: 3
    restart: unless-stopped
    stop_grace_period: 30s
    # Optional: run as a specific UID/GID so the bind mount is writable
    # user: "${PUID:-0}:${PGID:-0}"
```

Start it:

```sh
cd /srv/physiobase
podman-compose up -d
```

The container runs as **root** by default. If your data directory belongs to another
user, uncomment `user:` and set `PUID`/`PGID` in `.env` accordingly – the container
runtime then resolves the IDs (the `PUID`/`PGID` variables inside the image itself
are informational only; Podman/Docker do not read them automatically).

For automatic start on boot, create a systemd unit (replace the paths):

```ini
# /etc/systemd/system/physiobase.service
[Unit]
Description=PhysioBase
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
WorkingDirectory=/srv/physiobase
ExecStart=/usr/bin/podman-compose up -d
ExecStop=/usr/bin/podman-compose down
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
```

```sh
systemctl daemon-reload
systemctl enable --now physiobase.service
```

Back up `./data` regularly – it holds the SQLite database, media and documents.
See [data and backups](backups.md).

### Local build with Compose

With the repository's `compose.yml` (builds locally instead of pulling):

```sh
cp .env.example .env
podman-compose up -d
```

`compose.yml` builds the image, mounts `./data` and publishes port 8080. It also
mounts `/etc/localtime` read-only and sets `TZ` (host value, otherwise
`Europe/Berlin`), so dates, appointment times and the ICS feed use the practice's
time zone including daylight saving. The zone data is embedded in the binary as
well, so neither a tzdata package nor network access is needed at build time.

### From source / container registry mirror

When pulling base images directly from Docker Hub hits its anonymous rate
limit, use Google's mirror (the build files already do):

```sh
podman pull mirror.gcr.io/library/golang:1.27.5-alpine
podman tag  mirror.gcr.io/library/golang:1.27.5-alpine docker.io/library/golang:1.27.5-alpine
```

From source:

```sh
go build -o physiobase ./cmd/physiobase
echo 'your-password' | ./physiobase hash-password
PHYSIOBASE_USERNAME=admin PHYSIOBASE_PASSWORD_HASH='$2a$12$…' ./physiobase
```

Then open http://localhost:8080. An empty database gets a few sample entries
(tagged *Beispiel*) so the structure is visible. They can be deleted.

### Commands

| Command | Purpose |
|---|---|
| `physiobase` | Start the server |
| `physiobase hash-password` | Read a password from stdin, print its bcrypt hash |
| `physiobase healthcheck` | Exit 0 if `/healthz` answers; used by the container health check |
| `physiobase seed-assessments` | Add the built-in assessment reference entries to an existing database |

For local evaluation with fictional data only. Review [hosting](hosting.md) and [compliance](compliance.md) before considering any deployment involving health data. The Compose example publishes port 8080; restrict access appropriately. Prefer a pinned release tag for controlled deployments. See [configuration](configuration.md).
