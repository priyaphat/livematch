#!/bin/sh
set -eu
umask 077

# Run from the Docker host as the existing backup user. Restic repository and
# password are provided via the existing environment or a private env file.
: "${RESTIC_REPOSITORY:?Configure a Restic repository first}"
backup_dir=${LIVEMATCH_BACKUP_DIR:-/DATA/AppData/livematch-backend/backups}
postgres=${LIVEMATCH_POSTGRES_CONTAINER:-livematch-postgres-1}
backend=${LIVEMATCH_BACKEND_CONTAINER:-livematch-backend-1}
docker=${DOCKER_BIN:-/usr/bin/docker}
mode=${LIVEMATCH_MEDIA_CLEANUP_MODE:---dry-run}
case "$mode" in
  --dry-run|--apply) ;;
  *) echo 'Invalid media cleanup mode' >&2; exit 2 ;;
esac

mkdir -p "$backup_dir"
exec 9>"$backup_dir/.media-backup.lock"
flock -n 9
stamp=$(TZ=Asia/Bangkok date '+%F')
dump="$backup_dir/livematch_$stamp.backup"
work=$(mktemp "$backup_dir/.livematch_$stamp.XXXXXX")
trap 'rm -f "$work"' EXIT

mount_source() {
  "$docker" inspect --format '{{range .Mounts}}{{if eq .Destination "'"$1"'"}}{{println .Source}}{{end}}{{end}}' "$backend"
}

booking=$(mount_source /var/lib/livematch/booking-slips)
tournament=$(mount_source /var/lib/livematch/tournament-files)
media=$(mount_source /var/lib/livematch/media)
bells=$(mount_source /var/lib/livematch/announcement-bells)
for root in "$booking" "$tournament" "$media" "$bells"; do
  if [ -z "$root" ] || [ ! -d "$root" ]; then
    echo 'A required LiveMatch file volume could not be located' >&2
    exit 1
  fi
done

"$docker" exec "$postgres" pg_dump -U livematch -d livematch -Fc >"$work"
test -s "$work"
"$docker" exec -i "$postgres" pg_restore --list <"$work" >/dev/null
mv -f "$work" "$dump"

# One Restic snapshot pairs the database dump with all uploaded file roots.
# Unchanged file chunks are reused automatically across snapshots.
restic backup --tag livematch --tag "livematch-$stamp" -- "$dump" "$booking" "$tournament" "$media" "$bells"
"$docker" exec "$backend" livematch-backend media-cleanup "$mode"
