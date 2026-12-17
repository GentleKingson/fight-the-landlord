#!/usr/bin/env bash
set -euo pipefail
umask 077

# Usage: backup-sqlite.sh data/game.sqlite /secure/backups/game.sqlite
source_path=${1:?provide the source database path}
backup_path=${2:?provide a new backup file path}
if [[ -e "$backup_path" || -e "$backup_path.sha256" ]]; then
  echo "Refusing to overwrite an existing backup" >&2
  exit 1
fi
backup_tmp=$(mktemp "${backup_path}.XXXXXX")
trap 'rm -f "$backup_tmp"' EXIT
python3 - "$source_path" "$backup_tmp" <<'PYTHON'
import sqlite3
import sys
from contextlib import closing
from pathlib import Path

uri = Path(sys.argv[1]).resolve(strict=True).as_uri() + "?mode=ro"
with closing(sqlite3.connect(uri, uri=True)) as source, closing(sqlite3.connect(sys.argv[2])) as target:
    source.backup(target)
    if target.execute("PRAGMA integrity_check").fetchall() != [("ok",)]:
        sys.exit("SQLite integrity check failed")
PYTHON
ln "$backup_tmp" "$backup_path"
set -C
sha256sum "$backup_path" > "$backup_path.sha256"
echo "Backup saved: $backup_path"
