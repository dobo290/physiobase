# Configuration

All configuration is through environment variables. Templates and static files
are embedded in the binary.

| Variable | Default | Purpose |
|---|---|---|
| `PHYSIOBASE_SETUP_TOKEN` | generated | One-time first-admin code, 24–256 bytes if supplied; otherwise printed at startup during setup |
| `PHYSIOBASE_USERNAME` | — | Optional first admin for unattended setup; requires the password hash |
| `PHYSIOBASE_PASSWORD_HASH` | — | bcrypt hash of that admin's password (first start only) |
| `PHYSIOBASE_PORT` | `8080` | Listen port (application, keep LAN-only) |
| `PHYSIOBASE_SITE_PORT` | — | Optional public website port; empty = website listener off; must differ from the application port |
| `PHYSIOBASE_SITE_URL` | — | Public website address used for canonical URLs and `sitemap.xml` (for example `https://physio.example.com`) |
| `PHYSIOBASE_SITE_STATS` | `off` | `on` enables consent-based visitor statistics on the public website; `off` sets no cookies |
| `PHYSIOBASE_DATA_DIR` | `./data` | Root for everything below |
| `PHYSIOBASE_DB_PATH` | `<data>/physiobase.db` | SQLite database |
| `PHYSIOBASE_MEDIA_DIR` | `<data>/medien` | Uploads of the knowledge base |
| `PHYSIOBASE_DOCS_DIR` | `<data>/patienten` | Patient documents (scans, photos) |
| `PHYSIOBASE_BACKUP_DIR` | `<data>/backup` | Daily database backups |
| `PHYSIOBASE_BACKUP_KEEP` | `14` | Backups to keep; `0` turns them off |
| `PHYSIOBASE_PRACTICE_NAME` | `PhysioBase` | Default practice name; can be changed on the settings page |
| `PHYSIOBASE_PRACTICE_ADDRESS` | — | Default address; can be changed on the settings page |
| `PHYSIOBASE_PUBLIC_URL` | `$PHYSIOBASE_BASE_URL` | Address reachable from outside, used for calendar links |
| `PHYSIOBASE_BASE_URL` | — | External URL; an `https://` value makes cookies `Secure` and enables HSTS |
| `PHYSIOBASE_SMTP_HOST` | — | SMTP server; empty turns email off |
| `PHYSIOBASE_SMTP_PORT` | `587` | SMTP port |
| `PHYSIOBASE_SMTP_SECURITY` | `starttls` | `ssl` (implicit TLS, usually 465), `starttls` (587) or `none` (tests only) |
| `PHYSIOBASE_SMTP_USER` | — | SMTP login |
| `PHYSIOBASE_SMTP_PASSWORD` | — | SMTP password |
| `PHYSIOBASE_SMTP_FROM` | `$PHYSIOBASE_SMTP_USER` | Sender address; the practice name is the display name |
| `PHYSIOBASE_SEED` | `1` | Insert sample entries into an empty database |
| `PHYSIOBASE_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `PHYSIOBASE_LOG_FORMAT` | `text` | `text` or `json`; logs go to stderr |
| `PHYSIOBASE_ADMIN_STRONG_AUTH` | `0` | Require a fresh TOTP or passkey confirmation before Admin accounts can access the application (account setup remains available) |
| `PHYSIOBASE_REQUIRE_MFA` | `0` | Require TOTP or a passkey for **all** user accounts before accessing the application (ASVS V6.3.3; recommended for production, ignored in demo mode) |
| `PHYSIOBASE_PATIENT_ACCESS` | — | Optional override for per-patient therapist access rights (`all` or `assigned`; empty = configurable in `/admin/einstellungen`, default `all`) |
| `PHYSIOBASE_IDLE_TIMEOUT` | `0` (off) | Optional sliding session idle timeout as a Go duration (for example `30m` or `2h`); when unset or `0`, sessions remain valid for 30 days until logout |
| `PHYSIOBASE_FORM_HOSTS` | built-in list | Extra comma-separated HTTPS hostnames allowed when importing modular assessment forms by URL |
| `PHYSIOBASE_RETENTION_YEARS` | `10` | Retention period for patient records in years (§ 630f Abs. 3 BGB). `0` disables the deletion guard – only for tests or throw-away instances |

Users live in the database. On first start, `PHYSIOBASE_USERNAME` and
`PHYSIOBASE_PASSWORD_HASH` create the first admin. With neither field and no users, non-demo installations
offer [browser setup](installation.md#first-admin). Providing only one field
on an empty database fails closed. There is no mode without login.
The UI uses a supported `pb_lang` cookie (de/en/nl), then the browser's
`Accept-Language` preference, then German. No language variable is required.
Passkeys need `PHYSIOBASE_BASE_URL` set to the `https://` address of the app.

## Container user (PUID / PGID)

The image runs as **root** by default. The `PUID` and `PGID` variables declared in
the `Containerfile` are **informational only** – neither Podman nor Docker read
them automatically. To actually change the process identity, set the user in the
Compose file:

```yaml
services:
  physiobase:
    user: "${PUID:-0}:${PGID:-0}"
```

The bound data directory must belong to that UID/GID. If you use a different
identity, prepare the directory beforehand:

```sh
mkdir -p /srv/physiobase/data
chown -R 1000:1000 /srv/physiobase/data
```

Alternative: start the container with `--user 1000:1000` on the command line.
For productive installations an unprivileged process is recommended; running
root inside a container is not the same as root on the host, but it widens the
attack surface inside the container. Additional hardening options on the runtime
side: `--cap-drop=ALL --security-opt no-new-privileges --read-only` with a
writable `/data` mount.
