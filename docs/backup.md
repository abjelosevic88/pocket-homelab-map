# Backup

Everything lives in `DATA_DIR`: the SQLite file `pocket-map.db` (WAL mode) and `core.token*` (the Pocket Core registration). Take a consistent copy of the database with `pocket-map backup` (writes `DATA_DIR/backups/pocket-map-<time>.db` with `VACUUM INTO`) or Settings → Backup & data → Download database (admin). Back up that copy, not the live file.

Restore: stop the app, replace `pocket-map.db` (remove `-wal`/`-shm` files), start.

What the layers show lives in the other apps and is backed up with them. Every person can also export their own spots, lines and views as JSON (`/api/v1/export.json`, back in with Settings → Backup & data, twice is the same as once), as GPX or GeoJSON for other map apps, and their spots as CSV.
