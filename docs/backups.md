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

Admins can also manage snapshots in the UI under `/admin/backup`: list existing
snapshots, trigger an on-demand `VACUUM INTO` snapshot verified with
`PRAGMA integrity_check`, and download snapshots (`Cache-Control: private,
no-store`, audit-logged; disabled in demo mode).

Restore (currently via shell): stop the server, copy a backup to
`physiobase.db`, delete `physiobase.db-wal` and `physiobase.db-shm`, start
again.
