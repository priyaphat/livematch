# กู้คืน VPS และนำ LiveMatch ขึ้นใช้งานอย่างปลอดภัย

Hostinger รายงานกิจกรรมสแกนระบบอื่นจาก VPS ภาพ error เดิมมีลักษณะสอดคล้องกับช่องโหว่ Vite Dev Server [GHSA-p4f5-76q4-ffq7](https://github.com/vitejs/vite/security/advisories/GHSA-p4f5-76q4-ffq7) แต่ต้องตรวจหลักฐานบนเครื่องเพื่อระบุทางเข้าจริง รวมถึงบริการอื่นที่ใช้ VPS ร่วมกัน

## 1. ควบคุมเหตุการณ์ก่อนเปิดเว็บ

จากเครื่องที่เชื่อถือได้ ให้เข้าผ่าน hPanel และเก็บอีเมลแจ้งเหตุพร้อมเวลาและปลายทางที่ผู้ให้บริการรายงาน ตั้ง firewall ของผู้ให้บริการให้จำกัด SSH เฉพาะ IP ผู้ดูแล และ HTTP/HTTPS เฉพาะสถาปัตยกรรม reverse proxy ที่ใช้จริง ระงับการเข้าถึงพอร์ต Dev Server, PostgreSQL, pgAdmin และ Docker API จากภายนอก ตรวจทั้ง IPv4/IPv6 เพราะ Docker publish port สามารถข้ามกฎบางส่วนของ firewall บน host ได้ [Docker port publishing](https://docs.docker.com/engine/network/port-publishing/)

สำรอง snapshot ของ VPS สำหรับการตรวจสอบ และสำรอง DB พร้อม media ทั้งสามพื้นที่ไปยังพื้นที่แยกที่มีสิทธิ์จำกัด ทดสอบกู้คืนแยกจากระบบจริงก่อนเปลี่ยนข้อมูลสำคัญ ใช้แนวทางที่ [README-media-backup.md](README-media-backup.md) ระบุ ตรวจและแยกไฟล์ที่สงสัยก่อนนำข้อมูลไปกู้คืน

## 2. ตรวจเครื่องเมื่อ SSH หรือ console กลับมาใช้ได้

เก็บผลต่อไปนี้ไว้ในพื้นที่ส่วนตัวของผู้ดูแล โดยตรวจว่ามีข้อมูลความลับก่อนแชร์กับทีม

```bash
date -Is
uptime
ss -lntup
ss -ntup
ps -eo pid,ppid,user,comm,%cpu,%mem --sort=-%cpu | head -n 40
docker ps -a --format 'table {{.Names}}\t{{.Image}}\t{{.Ports}}\t{{.Status}}'
docker stats --no-stream
systemctl list-timers --all
systemctl list-unit-files --state=enabled
last -ai | head -n 40
journalctl --since '48 hours ago' -u ssh -u sshd --no-pager
```

ตรวจ cron ของ root/ผู้ใช้, systemd units, authorized SSH keys, Docker log และ image/container mounts ของแต่ละบริการ เทียบเหตุการณ์ตามเวลาที่ Hostinger แจ้ง ใช้ Malware Scanner ใน hPanel และดำเนินการตามที่ผู้ให้บริการกำหนด [คู่มือ Hostinger](https://www.hostinger.com/support/8224050-how-to-secure-your-vps-from-abusive-activity-at-hostinger/)

การตรวจ scanner ผ่านเพียงครั้งเดียวไม่รับรองว่าเครื่องสะอาด หากมีหลักฐานรันคำสั่งระดับ host หรือมี persistence ให้สร้าง VPS จากระบบปฏิบัติการใหม่และกู้คืนเฉพาะข้อมูลที่ตรวจสอบแล้ว เก็บหลักฐานเดิมไว้แยกเพื่อการตรวจสอบ

## 3. ปิดช่องโหว่และหมุนข้อมูลรับรอง

- อัปเดตระบบปฏิบัติการ Docker Engine, Node/Go และ package lockfiles ทุกโปรเจกต์ รวมถึงเว็บอื่นบน VPS ตรวจ `npm audit` และ `govulncheck ./...` ในโค้ดจากแหล่งที่เชื่อถือได้
- Production ของ LiveMatch ใช้ static Nginx images สำหรับ frontend, pos, tournament และ Go backend. ห้ามใช้ development Compose, Vite preview หรือ Tournament prototype server บนอินเทอร์เน็ต
- หมุน root/SSH keys, hosting/Cloudflare, registry, Git, DB role password, admin/staff sessions และ API keys ของ Google, Telegram, SlipOK, SMTP จากเครื่องที่เชื่อถือได้ ตรวจ integration และ webhook ใหม่ทีละบริการ
- เปลี่ยน PostgreSQL role password และค่า connection string ให้ตรงกันตามขั้นตอนที่วางไว้ การเปลี่ยนตัวแปร `POSTGRES_PASSWORD` ใน Compose อย่างเดียวไม่เปลี่ยนรหัสผ่าน role ของฐานเดิม
- ตั้ง `POSTGRES_PASSWORD` ใน `.env` ให้ตรงกับรหัสของ role ปัจจุบันก่อน deploy และเปลี่ยนเป็นรหัสใหม่ในช่วงหมุน credentials ที่เตรียมไว้. Production backend จะปฏิเสธ `SUPERADMIN_PASSWORD` ที่ยังเป็นรหัสเริ่มต้นหรือสั้นกว่า 12 ตัวอักษร ตั้งรหัสแบบสุ่มยาวก่อนเปิด backend และการเปลี่ยนรหัสนี้จะเพิกถอน backoffice sessions เดิม. ตั้ง `PGADMIN_DEFAULT_PASSWORD` เมื่อจำเป็นต้องเปิด pgAdmin
- `APP_ENCRYPTION_KEY` อาจใช้ถอดรหัสค่าเดิมใน DB. ก่อนหมุน key ให้สำรอง ตรวจรายการที่เข้ารหัส และวางขั้นตอน decrypt/re-encrypt หรือออก API key ใหม่อย่างปลอดภัย

## 4. ตรวจ config และ deploy หลังยืนยันเครื่องปลอดภัย

บน VPS ให้ตรวจว่า project name, volume ที่ใช้งาน และ reverse proxy ตรงกับระบบเดิมก่อน deploy. Production Compose ที่ปรับแล้ว bind พอร์ตแอปบน `127.0.0.1` และ PostgreSQL อยู่ใน Docker network. ถ้า reverse proxy อยู่ใน container ให้เชื่อมผ่าน network ที่กำหนดและ upstream ชื่อ service แทนการเปิด port สาธารณะ

```bash
cd /opt/docker/livematch
docker compose -p livematch -f docker-compose.prod.yml config --quiet
docker compose -p livematch -f docker-compose.prod.yml ps
docker compose -p livematch -f docker-compose.prod.yml build --pull --no-cache backend frontend pos tournament
docker compose -p livematch -f docker-compose.prod.yml up -d --no-deps backend frontend pos tournament
docker compose -p livematch -f docker-compose.prod.yml ps
curl -fsS http://127.0.0.1:8082/health
```

คำสั่งนี้ rebuild เฉพาะสี่บริการและรักษา PostgreSQL/container/volume เดิมไว้ หาก pgAdmin หรือ PostgreSQL ที่รันอยู่ยัง publish พอร์ตเดิม ให้ firewall ปิดการเข้าถึงทันที แล้วจัดช่วงดูแลเพื่อปรับ network binding ของ container เหล่านั้นตามที่ผู้ใช้อนุมัติ ห้ามใช้ `docker compose down -v`, volume prune หรือคำสั่ง reset DB ในขั้นตอนนี้

ตรวจ production ต่อผ่าน reverse proxy ว่า Login, POS cash/QR, Hold/Recall, Tournament PWA, Public registration และ media permission ทำงานครบ และ origin ที่ไม่ได้รับอนุญาตไม่ได้รับข้อมูล. เปรียบเทียบ network และ log ของช่วงใช้งานปกติกับช่วงเกิดเหตุ ติดตาม outbound traffic และการแจ้งเตือนจากผู้ให้บริการก่อนเปิดบริการที่เหลือ

## 5. ผลตรวจโค้ดและ build ก่อนนำขึ้นใช้

- Vite ของ Match และ Tournament เป็น 8.4.5 และ POS เป็น 6.4.6 หลังอัปเดต dependency และ lockfile
- `npm audit` ทั้งสามโครงการไม่พบรายการระดับ High หรือ Critical ส่วน Match และ Tournament ยังมีรายการ Moderate ใน dependency สำหรับ build/test อยู่ 4 รายการต่อโครงการ
- `govulncheck ./...` ไม่พบช่องโหว่ที่เข้าถึงได้จากโค้ด Go ที่ตรวจ และ Go integration tests ผ่านบน PostgreSQL แยก
- Production Docker build ผ่านทั้ง backend, frontend, pos และ tournament ทดสอบเปิดรูปซ้ำผ่าน Nginx โดยเบราว์เซอร์ใช้แคชในทั้งสามแอป และทดสอบพักบิล เรียกคืนบิลหาร รวมถึงป้องกันการแก้บิลที่ชำระบางส่วนแล้ว
- เพิ่ม `apk upgrade --no-cache` ใน runtime image ทั้งสี่รายการ หลังสแกนด้วย Trivy และ rebuild แล้ว ไม่พบรายการระดับ High หรือ Critical ใน Alpine ของทั้งสี่ image และ Go binary ของ backend ตามฐานช่องโหว่ที่ใช้ตรวจ
- ผลตรวจนี้ครอบคลุมโค้ดและสภาพแวดล้อมทดสอบ ต้องตรวจระบบปฏิบัติการและ container ที่รันจริงของ VPS ตามขั้นตอนด้านบนด้วย
