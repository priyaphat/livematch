# POS multi-terminal polling load test

ตัวทดสอบนี้จำลองหลายเครื่องเปิด POS พร้อมกัน โดย Login เพียงครั้งเดียวแล้วแต่ละ virtual client ยิงเฉพาะ `GET` ไปที่ยอดค้าง ประวัติ สินค้า และสรุปสต็อก ไม่มีการขาย ชำระเงิน หรือแก้ข้อมูล

รัน Local QA:

```powershell
./qa/pos-regression/run-load.ps1 -Clients 20 -DurationSeconds 60
```

รันผ่าน Reverse Proxy บน Hostinger ต้องยืนยัน `-AllowRemote` และกำหนดบัญชีทดสอบผ่าน environment variable:

```powershell
$env:POS_IDENTIFIER = 'load-test@example.com'
$env:POS_SECRET = '...'
./qa/pos-regression/run-load.ps1 -BaseURL 'https://your-domain.example' -Clients 30 -DurationSeconds 180 -AllowRemote
```

เกณฑ์ผ่านเริ่มต้น: p95 ไม่เกิน 2 วินาที, error rate ไม่เกิน 1%, ไม่มี `429` จาก polling และไม่มี `5xx` ผล JSON จะอยู่ใน `results/` และ failure ทุกตัวเก็บ Request ID สำหรับค้นใน CloudPanel log

ใช้ `-Synchronized` เพื่อจำลองทุกเครื่องยิงพร้อมกัน (thundering herd) และใช้แบบปกติเพื่อจำลอง polling ที่มี jitter ใกล้การใช้งานจริง

## Tournament performance (local QA)

These scripts target the isolated Compose QA database and backend, with synthetic fixtures. The benchmark fixture owner is `qa-admin-a`. The performance fixtures are `qa-tournament-small` (100 entries/32 matches), `qa-tournament-perf` (500/128), and `qa-tournament-large` (2,000/256). The separate `qa-tournament-score` fixture contains the live `qa-score-match` assigned to QA director `qa-score-director`. The scripts expect those fixtures to already exist; they do not seed or reset the database.

Run the HTTP benchmark from the repository root with the QA services running:

```powershell
$env:BENCH_PHASE = 'after'
$env:BENCH_ROUNDS = '3'
$env:RESULT_FILE = "$env:TEMP/tournament-full-after.json"
node qa/pos-regression/load/tournament-load.mjs
```

Set `TOURNAMENT_QA_ID` and `TOURNAMENT_QA_TOKEN` to `qa-tournament-small` / `qa-perf-small` or `qa-tournament-large` / `qa-perf-large` to run the other sizes. `BENCH_PHASE=before` selects the original API projections; timing the original implementation requires its original backend build. Each burst has 75 public viewers, 15 form readers, 5 owner requests, and 5 director requests.

For browser checks, build the Tournament app and start its Vite preview on port 5281 with `VITE_DEV_API_PROXY=http://localhost:8182`. The QA backend permits this preview origin. Playwright must already be installed under `qa/pos-regression`.

```powershell
$env:BENCH_PHASE = 'after'
$env:RESULT_FILE = "$env:TEMP/tournament-browser-after.json"
node qa/pos-regression/load/tournament-browser.mjs
node qa/pos-regression/load/tournament-offline-browser.mjs
node qa/pos-regression/load/tournament-sse-load.mjs
```

The browser timings include a 350 ms stabilization wait. The last two scripts write real score events to **the synthetic QA match only**; ensure it is still live and has room for the test points. The SSE check uses 85 simultaneous streams and 15 form readers, verifies receipt of both points, and verifies that retrying an event does not add another point.

## POS product Excel and legacy palette QA

`pos-excel-import-browser.mjs` runs the actual workbook import against a dedicated, empty QA Owner account with POS enabled. Set `POS_IMPORT_FILE` to the workbook path and `POS_IMPORT_QA_EMAIL` to a fresh `qa-excel-...@example.invalid` fixture using the QA password. It creates one duplicate product with primary stock 7 and secondary stock 3, verifies the error preview and metadata update, confirms all 218 rows from the supplied workbook, and verifies the three exported quantities. It writes only to the dedicated QA tenant on port 5275. The fixture must be fresh for each run.

`pos-legacy-theme-browser.cjs` runs six login palettes and all seven POS navigation pages in light and dark modes using an installed legacy Chromium executable. Set `POS_LEGACY_PLAYWRIGHT` to the matching Playwright module directory and `POS_LEGACY_CHROME` to the executable path. By default, it uses the local Chrome 106 QA installation in the temp directory. It logs into the standard QA owner and only opens pages / changes browser-local appearance.
