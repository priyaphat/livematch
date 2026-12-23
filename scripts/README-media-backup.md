# LiveMatch media migration and backups

Deploy the backend and web apps together. Keep the existing PostgreSQL, booking slip and tournament file volumes in place. Compose also uses `livematch_media` and `announcement_bells`.

## ตรวจรูปที่หายก่อน rebuild

บน server ตรวจชื่อ project และ mount จริงก่อนเปลี่ยน container โดยเฉพาะกรณี Compose เก่าเคยเขียนรูปไว้ใน writable layer ของ container

```sh
cd /opt/docker/livematch
docker inspect livematch-backend-1 --format '{{range .Mounts}}{{println .Name .Source .Destination}}{{end}}'
docker volume ls
docker exec livematch-backend-1 sh -c 'for d in /var/lib/livematch/media /var/lib/livematch/tournament-files /var/lib/livematch/booking-slips /var/lib/livematch/announcement-bells; do echo "$d"; du -sh "$d"; done'
```

ตรวจว่ามีทั้งสี่ mount โดยใช้ชื่อ project และ volume เดิม ถ้าขาด mount ให้สำรองไฟล์ที่ยังอ่านจาก container เก่าได้ด้วย `docker cp` ไปยังโฟลเดอร์กู้คืนส่วนตัวก่อน recreate และเปรียบเทียบกับ volume เก่าที่อาจยังอยู่ ห้าม mount volume ว่างทับไฟล์ต้นทางโดยยังไม่มีสำเนา ห้ามใช้ `down -v` หรือ `volume prune`.

หลังเก็บสำเนาและตรวจ config แล้ว ให้ rebuild เฉพาะบริการแอป ใช้ไฟล์ Compose production ที่ตรงกับ server และ project เดิม เช่น

```sh
docker compose -p livematch -f docker-compose.prod.yml build backend frontend pos tournament
docker compose -p livematch -f docker-compose.prod.yml up -d --no-deps backend
docker compose -p livematch -f docker-compose.prod.yml ps
docker compose -p livematch -f docker-compose.prod.yml up -d --no-deps frontend pos tournament
```

Backend ตรวจ mount ทั้งสี่เมื่อ `MEDIA_REQUIRE_MOUNTS=true` และตรวจการเขียนไฟล์ชั่วคราวก่อนเปิดบริการ หากขึ้น `upload storage ... is not mounted` ให้ตรวจ mount เดิมก่อนเริ่มบริการ คำสั่งตรวจต่อไปนี้อ่านข้อมูลและไฟล์ ไม่แก้รายการหรือไฟล์ต้นฉบับ

```sh
docker exec livematch-backend-1 livematch-backend media-audit --dry-run --recover-legacy
docker exec livematch-backend-1 livematch-backend media-cleanup --dry-run
docker exec livematch-backend-1 livematch-backend media-migrate --dry-run
```

`media-audit` รายงาน referenced, valid, missing, invalid, recoverable และ missing-metadata ส่วน cleanup dry-run รายงานไฟล์ที่ไม่ถูกอ้างอิง รูปเสียหรือ checksum ไม่ตรงต้องเก็บไว้ตรวจด้วยตนเอง กู้ได้เฉพาะไฟล์ที่ตรวจ SHA-256 และขนาดตรงกับ metadata ปัจจุบัน

## กู้ไฟล์จากสำเนาและข้อมูลเดิม

กู้คืน Restic snapshot หรือคัดลอกไฟล์จาก volume เดิมไปยังพื้นที่แยก จัดโครงสร้าง `media/`, `tournament/`, `booking/` ตาม relative path ภายใน volume เดิม ให้สิทธิ์เฉพาะผู้ดูแล แล้วทดสอบบน stack แยก จากนั้นจึงคัดลอกโฟลเดอร์สำรองที่ตรวจสอบแล้วเข้า container เพื่อให้คำสั่ง audit เข้าถึงได้ (ตัวอย่างชื่อโฟลเดอร์ชั่วคราว)

```sh
docker cp /path/to/verified-recovery livematch-backend-1:/tmp/livematch-media-recovery
docker exec livematch-backend-1 livematch-backend media-audit --dry-run --recover-from /tmp/livematch-media-recovery --recover-legacy
docker exec livematch-backend-1 livematch-backend media-audit --apply --recover-from /tmp/livematch-media-recovery --recover-legacy
docker exec livematch-backend-1 livematch-backend media-audit --dry-run --recover-legacy
```

หากมีเฉพาะ Base64/bytea ที่ยังเหลือ สามารถใช้ `media-audit --dry-run --recover-legacy` แล้ว `media-audit --apply --recover-legacy` หลังตรวจรายงาน คำสั่งซ่อมจะเติมไฟล์ที่หายโดยตรวจ hash และไม่เขียนทับไฟล์ที่มีอยู่ ไม่ restore ฐานข้อมูลทั้งก้อน รูปที่ metadata สูญหายหรือ checksum ผิดต้องตรวจจาก backup แยกเพื่อยืนยัน ID/เจ้าของก่อนซ่อมด้วยวิธีเฉพาะรายการ

หาก volume เดิมมีไฟล์เดียวกันอยู่ภายใต้ชื่อเก่า ให้เพิ่ม `--recover-existing` ร่วมกับ dry-run เพื่อค้นหาไฟล์ที่ขนาดและ SHA-256 ตรงกันใน volume นั้นก่อนใช้ `--apply --recover-existing` หลังตรวจผล

รักษาโหมด cleanup เป็น dry-run จนกู้คืนและตรวจสอบเสร็จ เก็บสำเนา recovery ไว้ในพื้นที่ส่วนตัวและจัดการตามรอบ backup ที่กำหนด

## Legacy Base64 migration

Run the inventory and copy commands from the Docker host. The copy command leaves the original values intact. Repeat it to process additional batches. Check its log for invalid or missing images.

```sh
docker exec livematch-backend-1 livematch-backend media-migrate --dry-run
docker exec livematch-backend-1 livematch-backend media-migrate --apply --batch-size 100
```

If a batch repeatedly reports invalid rows, retain them for review and resume the affected source with `--source table.column --after-id ID` using the cursor printed in the log. A row changed since the copy is kept intact and becomes eligible for copying again.

Take a fresh backup after copying the files. Restore its SQL archive and all four uploaded file roots into an isolated stack and exercise image reads and representative receipts. Only then finalize a batch. Repeat until the inventory is clear.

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
