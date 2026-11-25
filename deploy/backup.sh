#!/usr/bin/env sh
# Nightly encrypted Postgres backup. Run from the deploy/ directory, e.g. via cron:
#   15 3 * * *  cd /opt/raven/deploy && ./backup.sh >> backup.log 2>&1
#
# Needs `age` (https://age-encryption.org) and AGE_RECIPIENT set to your public key
# (age1...). Keep the matching private key off this server. Restoring also needs the
# same RAVEN_MASTER_KEY, so keep that in your password manager.
#
# Restore:
#   age -d -i key.txt backups/raven-<date>.sql.gz.age | gunzip | \
#     docker compose exec -T db psql -U raven raven
set -eu

: "${AGE_RECIPIENT:?set AGE_RECIPIENT to your age public key}"
DIR="${BACKUP_DIR:-./backups}"
KEEP_DAYS="${KEEP_DAYS:-14}"
mkdir -p "$DIR"

FILE="$DIR/raven-$(date -u +%Y-%m-%dT%H%M%SZ).sql.gz.age"
docker compose exec -T db pg_dump -U raven --no-owner --clean --if-exists raven \
  | gzip -9 \
  | age -r "$AGE_RECIPIENT" > "$FILE.partial"
mv "$FILE.partial" "$FILE"
echo "backup written: $FILE ($(du -h "$FILE" | cut -f1))"

find "$DIR" -name 'raven-*.sql.gz.age' -mtime +"$KEEP_DAYS" -print -delete

# Copy off-site, for example:
#   rclone copy "$DIR" remote:raven-backups
#   rsync -a "$DIR/" backup-host:/srv/raven-backups/
