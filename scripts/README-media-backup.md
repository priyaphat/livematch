# LiveMatch media migration and backups

Deploy the backend and web apps together. Keep the existing PostgreSQL, booking slip and tournament file volumes in place. Compose adds `livematch_media`.

Run the inventory and copy commands from the Docker host. The copy command leaves the original values intact. Repeat it to process additional batches. Check its log for invalid or missing images.

```sh
docker exec livematch-backend-1 livematch-backend media-migrate --dry-run
docker exec livematch-backend-1 livematch-backend media-migrate --apply --batch-size 100
```

If a batch repeatedly reports invalid rows, retain them for review and resume the affected source with `--source table.column --after-id ID` using the cursor printed in the log. A row changed since the copy is kept intact and becomes eligible for copying again.

Take a fresh backup after copying the files. Restore its SQL archive and all three file roots into an isolated stack and exercise image reads and representative receipts. Only then finalize a batch. Repeat until the inventory is clear.

```sh
docker exec livematch-backend-1 livematch-backend media-migrate --finalize --batch-size 100
docker exec livematch-backend-1 livematch-backend media-cleanup --dry-run
```

For an equivalent dump size comparison, restore one full snapshot into two isolated environments, finalize only one, and run `pg_dump -Fc` on both with the same PostgreSQL tool version.

Install Restic and configure a private repository and password with the cron user's environment. Place this example in the existing backup crontab after a successful manual backup and test restore. The schedule uses the cron host's timezone. The filename uses Bangkok time.

```cron
10 2 * * * /bin/sh /opt/docker/livematch/scripts/backup-livematch-media.sh >> /DATA/AppData/livematch-backend/backups/backup-error.log 2>&1
```

The script defaults to dry-run cleanup. Set `LIVEMATCH_MEDIA_CLEANUP_MODE=--apply` only after reviewing the report. Apply records the first unreferenced observation and keeps the bytes in place until a second check at least 30 days later. If the dump or Restic snapshot fails, the cleanup command is skipped. Review Restic retention independently of the cleanup window. Restore each file path from the same Restic snapshot as the database dump.
