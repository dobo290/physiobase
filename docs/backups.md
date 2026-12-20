# Data and backups

```
data/
├── physiobase.db        SQLite (WAL mode)
├── medien/              uploads of the knowledge base
├── patienten/           patient documents
├── zertifikate/         uploaded therapist qualification certificates
└── backup/              physiobase-YYYY-MM-DD_HHMMSS.db
```

The backups cover the database only. Uploads, patient documents and team
certificates are plain files that never change after upload; back up `medien/`,
`patienten/` and `zertifikate/` with your usual file backup or snapshots.

Do not copy `physiobase.db` while the server runs. In WAL mode, recent writes can
still be in `physiobase.db-wal`. Use the files in `backup/`; each one is a
complete, consistent database created via `VACUUM INTO`.

Admins can manage snapshots in the UI under `/admin/backup`:

- list existing SQLite snapshots,
- trigger an on-demand `VACUUM INTO` snapshot verified with `PRAGMA integrity_check`,
- run an isolated **Restore-Drill ("Restore testen")** on any listed snapshot
  (`POST /admin/backup/{file}/pruefen`), which copies the snapshot into a
  temporary directory without touching the live database, runs
  `PRAGMA integrity_check`, `PRAGMA foreign_key_check`, checks the schema
  version, counts core tables, computes SHA-256 and logs the result in the
  append-only `audit_log`,
- download snapshots admin-only (`Cache-Control: private, no-store`,
  audit-logged; disabled in demo mode).

## CLI verification and offline restore

To verify any backup file from the shell or automate regular restore drills:

```sh
physiobase restore-check /data/backup/physiobase-YYYY-MM-DD_HHMMSS.db [--json]
tests/run-restore-drill.sh [/path/to/backup.db]
```

To perform an actual offline restore, stop the server first, verify the backup,
and run `physiobase restore` (which re-verifies the snapshot, saves a
`pre-restore-…db` safety copy of the existing database, removes stale `-wal`/`-shm`
files and verifies the restored file):

```sh
# 1. Stop the PhysioBase container / service
# 2. Verify and restore
physiobase restore-check /data/backup/physiobase-YYYY-MM-DD_HHMMSS.db
physiobase restore /data/backup/physiobase-YYYY-MM-DD_HHMMSS.db
# 3. Start PhysioBase again and verify /healthz
```
