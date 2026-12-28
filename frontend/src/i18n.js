import { nextTick, ref, watch } from 'vue'
import { matchPhrases } from './matchPhrases'

const storageKey = 'livematch.language'

export const language = ref(localStorage.getItem(storageKey) || 'th')

export function setLanguage(nextLanguage) {
  language.value = nextLanguage === 'en' ? 'en' : 'th'
  localStorage.setItem(storageKey, language.value)
  document.documentElement.lang = language.value
}

export function toggleLanguage() {
  setLanguage(language.value === 'th' ? 'en' : 'th')
}

export function isEnglish() {
  return language.value === 'en'
}

export function t(th, en) {
  return isEnglish() ? en : th
}

export function levelText(level) {
  if (isEnglish()) {
    if (level === 'เบา') return 'Light'
    if (level === 'กลาง') return 'Medium'
    if (level === 'หนัก') return 'Heavy'
  }
  const labels = {
    light: { th: 'เบา', en: 'Light' },
    middle: { th: 'กลาง', en: 'Medium' },
    heavy: { th: 'หนัก', en: 'Heavy' }
  }
  return labels[level]?.[language.value] || level
}

export function memberTypeText(name) {
  if (name === 'สมาชิกทั่วไป') return t(name, 'Standard member')
  if (name === 'สมาชิกชมรม') return t(name, 'Club member')
  return name
}

const phrases = [
  ['หน้าแรก', 'Home'],
  ['แดชบอร์ด', 'Dashboard'],
  ['สมาชิก', 'Players'],
  ['จัดคู่', 'Pairing'],
  ['รอคิว', 'Queue'],
  ['แข่งอยู่', 'Live board'],
  ['ประวัติ', 'History'],
  ['ตั้งค่า', 'Settings'],
  ['ออกจากระบบ', 'Sign out'],
  ['Light mode', 'Light mode'],
  ['Dark mode', 'Dark mode'],
  ['Admin only', 'Admin only'],
  ['Admin access', 'Admin access'],
  ['จัด session แบดให้ลื่นขึ้น', 'Run badminton sessions smoothly'],
  ['เข้า dashboard เพื่อจัดสมาชิก สุ่มคู่ คุมสนามที่กำลังเล่น และดูค่าใช้จ่ายรายคนในที่เดียว', 'Open the dashboard to manage players, randomize pairs, control live courts, and review per-player costs.'],
  ['ยังไม่แสดงข้อมูลก่อนเข้าใช้งาน', 'Data stays hidden before access'],
  ['ผู้เล่นและข้อมูลสนามจะถูกซ่อนไว้จนกว่า admin จะกรอก passcode ถูกต้อง', 'Players and court data stay hidden until the admin passcode is correct.'],
  ['พร้อมใช้กับมือถือหน้างาน', 'Ready for mobile court-side use'],
  ['ปุ่มใหญ่ อ่านง่าย เหมาะกับการเปิดข้างสนามระหว่างจัดเกม', 'Large, readable controls for managing games beside the court.'],
  ['เข้าสู่ระบบผู้ดูแล', 'Admin sign in'],
  ['กรอก admin passcode ของ session', 'Enter the session admin passcode'],
  ['กรอก passcode', 'Enter passcode'],
  ['เข้า dashboard', 'Open dashboard'],
  ['สร้าง session ใหม่', 'Create new session'],
  ['ระบบจะสร้าง passcode สำหรับ admin', 'The system will generate an admin passcode'],
  ['สร้างแล้ว ใช้ passcode นี้เพื่อเข้า dashboard', 'Created. Use this passcode to open the dashboard'],
  ['สร้าง', 'Create'],
  ['ภาพรวมวันนี้', 'Today overview'],
  ['อัปเดตจากสมาชิก คิว สนามที่กำลังเล่น และประวัติการแข่งขัน', 'Updated from players, queue, live courts, and match history'],
  ['ผู้เล่นวันนี้', 'Players today'],
  ['คนที่เปิดใช้งานใน session', 'Active players in this session'],
  ['เกมทั้งหมด', 'Total games'],
  ['กำลังเล่น', 'Playing'],
  ['จบแล้ว', 'Finished'],
  ['เฉลี่ยเกมต่อคน', 'Average games per player'],
  ['ต่ำสุด', 'Min'],
  ['สูงสุด', 'Max'],
  ['ลูกแบดใช้จริง', 'Shuttles used'],
  ['ลูกแบดรวม', 'Total shuttle touches'],
  ['การเงิน', 'Finance'],
  ['รับแล้ว', 'Collected'],
  ['รายรับรวม', 'Total revenue'],
  ['ค้างชำระ', 'Unpaid'],
  ['คนค้างจ่าย', 'players unpaid'],
  ['สถานะสนาม', 'Court status'],
  ['เกมกำลังเล่น', 'live games'],
  ['รอลง', 'Queued'],
  ['สนาม', 'Court'],
  ['ผู้ชนะมากสุด', 'Top winners'],
  ['แพ้', 'Losses'],
  ['เสมอ', 'Draw'],
  ['แต้ม', 'Points'],
  ['เล่น', 'Played'],
  ['ชนะ', 'Wins'],
  ['ลงเล่นมากสุด', 'Most played'],
  ['ควรได้ลงรอบถัดไป', 'Should play next'],
  ['ระดับ', 'Level'],
  ['เพิ่มสมาชิก', 'Add player'],
  ['ชื่อสมาชิกใหม่', 'New player name'],
  ['ค้นหาชื่อหรือเลขสมาชิก', 'Search name or player number'],
  ['แชร์รายชื่อ', 'Share players'],
  ['แสดงสถานะจ่ายเงินในหน้าที่แชร์', 'Show payment status on shared page'],
  ['เลข', 'ID'],
  ['ชื่อ', 'Name'],
  ['เกม', 'Games'],
  ['ลูก', 'Shuttles'],
  ['ค่าใช้จ่าย', 'Cost'],
  ['สถานะ', 'Status'],
  ['จ่ายแล้ว', 'Paid'],
  ['ยังไม่ได้จ่าย', 'Unpaid'],
  ['ค้างจ่าย', 'Unpaid'],
  ['ทั้งหมด', 'All'],
  ['ก่อนหน้า', 'Previous'],
  ['ถัดไป', 'Next'],
  ['หน้า', 'Page'],
  ['จับคู่', 'Pair'],
  ['คูปองระดับมือ', 'Skill coupon'],
  ['คูปองระดับมือ / สิทธิ์สุ่ม', 'Skill coupon / random eligibility'],
  ['สิทธิ์สุ่ม', 'Random eligibility'],
  ['ยังไม่พร้อม', 'Not ready'],
  ['ไม่พบสมาชิกว่างให้เลือก', 'No available players to select'],
  ['เลือกสมาชิกคนที่ 1', 'Select player 1'],
  ['เลือกสมาชิกคนที่ 2', 'Select player 2'],
  ['ไม่พบสมาชิก', 'No players found'],
  ['สร้างคู่', 'Create pair'],
  ['ลบคู่', 'Remove pair'],
  ['ยังไม่มีคู่จับ', 'No pairs yet'],
  ['ยกเลิกการจับคู่', 'Cancel pairing'],
  ['เกมที่', 'Game'],
  ['เลือกสนาม', 'Select court'],
  ['สนามเต็ม', 'Courts full'],
  ['เริ่ม', 'Start'],
  ['ต้องเลือกสนามก่อนเริ่มการแข่งขัน', 'Select a court before starting the match'],
  ['ผู้เล่นว่างที่พร้อมสุ่มไม่พอสำหรับจัดคู่', 'Not enough ready available players to pair'],
  ['ลูกแบด', 'Shuttles'],
  ['ยืนยันเพิ่มลูกแบด', 'Confirm shuttle add'],
  ['จะได้รับเลขลูกแบดถัดไป', 'will receive the next shuttle number'],
  ['กลับ', 'Back'],
  ['เพิ่มลูกแบด', 'Add shuttle'],
  ['จบ', 'Finish'],
  ['ยกเลิก', 'Cancel'],
  ['จบการแข่งขัน', 'Finish match'],
  ['เลือกทีมที่ชนะสำหรับเกมที่', 'Choose the winning team for game'],
  ['เลือกผลการแข่งขันสำหรับเกมที่', 'Choose the match result for game'],
  ['ไม่ระบุ', 'Not specified'],
  ['หมายเหตุหลังจบเกม', 'Post-match note'],
  ['บันทึกผล', 'Save result'],
  ['ยกเลิกการแข่งขัน', 'Cancel match'],
  ['บันทึกหมายเหตุสำหรับเกมที่', 'Save a note for game'],
  ['บันทึกยกเลิก', 'Save cancellation'],
  ['ทีม A', 'Team A'],
  ['ทีม B', 'Team B'],
  ['เริ่ม', 'Start'],
  ['จบ', 'End'],
  ['ผู้ชนะ', 'Winner'],
  ['ผลการแข่งขัน', 'Result'],
  ['ค่าเข้าสนามต่อคน', 'Entry fee per player'],
  ['ค่าลูกแบด', 'Shuttle fee'],
  ['จับคู่ข้ามระดับมือ', 'Allow cross-level pairing'],
  ['สถานะหลังจบเกม', 'Post-match readiness'],
  ['จบเกมแล้วตั้งผู้เล่นเป็นยังไม่พร้อม และกลับไปแสดงแบบนั้นในหน้าจับคู่', 'After finishing a match, set players to Not ready on the pairing page'],
  ['ลำดับการสุ่ม', 'Random priority'],
  ['ระดับมือก่อน', 'Skill level first'],
  ['เกมน้อยก่อน', 'Fewest games first'],
  ['ชื่อสนาม', 'Court names'],
  ['จำนวนสนาม', 'Court count'],
  ['ชื่อสนามใหม่', 'New court name'],
  ['ระดับมือ', 'Skill levels'],
  ['ระดับมือใหม่', 'New skill level'],
  ['ลบสนาม', 'Remove court'],
  ['ลบระดับมือ', 'Remove skill level'],
  ['ระดับมือนี้ถูกใช้งานแล้ว', 'This skill level is in use'],
  ['สนามนี้ถูกใช้งานแล้ว', 'This court is in use'],
  ['รายชื่อสมาชิกและสรุปค่าใช้จ่าย', 'Player list and cost summary'],
  ['กำลังโหลดข้อมูล', 'Loading data'],
  ['ไม่พบรายชื่อที่ค้นหา', 'No matching players'],
  ['ยังไม่มีสมาชิก', 'No players yet'],
  ['อันดับ', 'Rank'],
  ['ค่าใช้จ่าย', 'Cost'],
  ['สร้างแล้ว', 'Created'],
  ['คัดลอกลิงก์แล้ว', 'Link copied'],
  ['คัดลอกลิงก์สมาชิก', 'Copy member link'],
  ['QR ลิงก์สมาชิก', 'Member link QR'],
  ['คัดลอกคิว', 'Copy queue'],
  ['QR คิว', 'Queue QR'],
  ['QR แสดงคิว', 'Queue QR'],
  ['ยังไม่มีคู่ที่รอยืนยัน', 'No pairings awaiting confirmation'],
  ['เลือกสิทธิ์สุ่มแล้วกดสุ่มคู่เพื่อสร้างคู่ก่อนส่งไปรอคิว', 'Select random eligibility, then press Random to create pairings before sending them to queue'],
  ['ยกเลิกจับคู่', 'Cancel pairing'],
  ['ยืนยัน', 'Confirm'],
  ['เกมที่ยืนยันแล้ว รอเลือกสนามและเริ่มการแข่งขัน', 'Confirmed games waiting for court selection and start'],
  ['ยังไม่มีเกมรอคิว', 'No queued games yet'],
  ['ยืนยันคู่จากหน้าจัดคู่ก่อน แล้วเกมจะมาแสดงที่นี่', 'Confirm pairings from the Pairing page first, then games will appear here'],
  ['QR ลิงก์คิวจัดคู่', 'Pairing queue QR'],
  ['สแกนเพื่อเปิดลิงก์ หรือคัดลอกลิงก์ด้านล่าง', 'Scan to open the link, or copy it below'],
  ['คัดลอกลิงก์', 'Copy link'],
  ['ลำดับคิวลงสนามและเกมที่กำลังแข่ง', 'Court queue and live matches'],
  ['ลำดับคิวรอลงสนาม', 'Waiting queue order'],
  ['ยังไม่มีคิวรอลงสนาม', 'No queued matches yet'],
  ['รอผู้ดูแลจัดคู่หรือเริ่มเกมถัดไป', 'Waiting for the admin to pair or start the next game'],
  ['รอเลือกสนาม', 'Waiting for court selection'],
  ['รอแข่ง', 'Waiting'],
  ['คัดลอกอัตโนมัติไม่ได้ ใช้ลิงก์ด้านล่างได้เลย', 'Could not copy automatically. Use the link below.'],
  ['ไม่พบข้อมูล session นี้', 'Session not found'],
  ['Passcode ไม่ถูกต้อง', 'Incorrect passcode'],
  ['สุ่มจับคู่ไม่สำเร็จ', 'Could not randomize pairs'],
  ['กำลังตรวจสอบ', 'Checking'],
  ['เข้าสู่ Supervisor', 'Open Supervisor'],
  ['รีเฟรช', 'Refresh'],
  ['ดูประวัติ', 'View history'],
  ['ยังไม่มีข้อมูลผู้ชนะ', 'No winner data yet'],
  ['ยังไม่มี session ในระบบ', 'No sessions yet'],
  ['ยังไม่มีประวัติเกมใน session นี้', 'No match history in this session yet'],
  ['จ่ายเงิน', 'Payment'],
  ['ยังไม่จ่าย', 'Unpaid'],
  ['เบา', 'Light'],
  ['กลาง', 'Medium'],
  ['หนัก', 'Heavy'],
  ['สนาม 1', 'Court 1'],
  ['สนาม 2', 'Court 2'],
  ['สนาม 3', 'Court 3'],
  ['สนาม 4', 'Court 4'],
  ['แบดวันอังคาร', 'Tuesday badminton'],
  ['แบดวันนี้', 'Today badminton'],
  ['ชั่วโมงเล่น', 'Playing hours'],
  ['วิธีใช้', 'Guide'],
  ['เช็คสนามและสมาชิกเป็นรายชั่วโมง แล้วกดบันทึก', 'Check courts and players by hour, then save'],
  ['ชั่วโมงสนาม', 'Court hours'],
  ['ชั่วโมงผู้เล่น', 'Player hours'],
  ['ค่าคอร์ด/ค่าสนาม', 'Court cost'],
  ['รวมจ่าย', 'Total cost'],
  ['สนามรายชั่วโมง', 'Courts by hour'],
  ['ลูกแบดรายชั่วโมง', 'Shuttles by hour'],
  ['สมาชิกเป็นรายชั่วโมง', 'Players by hour'],
  ['จำนวนลูก', 'Quantity'],
  ['ชื่อสมาชิก', 'Player name'],
  ['รายคนละ', 'Per player'],
  ['ชั่วโมง', 'Hour'],
  ['ชม.', 'hrs'],
  ['ใช้ค่าชั่วโมง', 'Use hourly pricing'],
  ['ค่าสนามต่อชั่วโมง', 'Court fee per hour'],
  ['ค่าใช้ session', 'Session fee'],
  ['ลูกแบดตอนเริ่มเกม', 'Initial shuttle on match start'],
  ['บันทึกชั่วโมงเล่นแล้ว', 'Playing hours saved'],
  ['บันทึกชั่วโมงเล่นไม่สำเร็จ', 'Could not save playing hours'],
  ['วิธีใช้ LiveMatch', 'LiveMatch guide'],
  ['วิธีใช้ LiveShare', 'LiveShare guide'],
  ['คู่มือสำหรับคิดค่าใช้จ่ายแบบรายชั่วโมง แยกสนาม สมาชิก และลูกแบดตามชั่วโมงที่เล่นจริง', 'A guide to hourly cost sharing by actual court, player, and shuttle usage'],
  ['คู่มือสำหรับจัดคู่แบดมินตัน ตั้งแต่ตั้งค่า สมาชิก จัดคู่ รอคิว แข่งอยู่ ประวัติ และแชร์ลิงก์', 'A guide to badminton pairing from settings and players through queue, live matches, history, and sharing'],
  ['1. ตั้งค่า', '1. Settings'],
  ['2. สมาชิก', '2. Players'],
  ['3. จัดคู่', '3. Pairing'],
  ['3. ชั่วโมงเล่น', '3. Playing hours'],
  ['4. รอคิว', '4. Queue'],
  ['4. การคำนวณ LiveShare', '4. LiveShare calculation'],
  ['5. แข่งอยู่', '5. Live board'],
  ['5. แดชบอร์ด / ค่าใช้จ่าย', '5. Dashboard / costs'],
  ['6. ประวัติ', '6. History'],
  ['6. ประวัติ / แชร์ลิงก์', '6. History / sharing'],
  ['7. การแชร์ลิงก์', '7. Link sharing'],
  ['7. ปิด session / read-only', '7. Close session / read-only'],
  ['8. ปิด session / read-only', '8. Close session / read-only'],
  ['ตั้งค่าเข้าสนามต่อคน เป็นค่าเริ่มต้นที่สมาชิก active ทุกคนต้องจ่าย', 'Set the entry fee that every active player pays'],
  ['ตั้งค่าลูกแบด เพื่อให้ระบบคูณจากจำนวนลูกที่ใช้จริงในหน้าแข่งอยู่และประวัติ', 'Set the shuttle fee so the system can calculate actual shuttle usage from live matches and history'],
  ['ใส่ค่าใช้ session ถ้ามีค่าใช้จ่ายกลางที่ต้องหารเฉลี่ยทุกคน', 'Enter a session fee when a shared cost must be split among all players'],
  ['ตั้งชื่อสนามและจำนวนสนามให้ตรงกับสนามจริงก่อนเริ่มจัดคิว', 'Set court names and count to match the venue before creating the queue'],
  ['ตั้งระดับมือ เช่น light, middle, heavy และเปิด/ปิดการจับคู่ข้ามระดับ', 'Set skill levels such as light, middle, and heavy, and enable or disable cross-level pairing'],
  ['เลือกสถานะหลังจบเกม เพื่อให้ผู้เล่นกลับไปเป็นไม่พร้อมหลังแข่งจบ', 'Choose post-match readiness so players can return as not ready after a match'],
  ['เปิดลูกแบดตอนเริ่มเกม ถ้าต้องการให้นับลูกแบด 1 ลูกทันทีเมื่อเริ่มแข่ง', 'Enable the initial shuttle to count one shuttle as soon as a match starts'],
  ['เพิ่มชื่อสมาชิกที่มาร่วมเล่น แล้วตรวจว่าทุกคน active อยู่ในรายการ', 'Add participating players and confirm everyone is active'],
  ['กดแก้ไขเพื่อเปลี่ยนชื่อ หรือลบ/ซ่อนสมาชิกที่ยังไม่มีประวัติใช้งาน', 'Edit names or remove and hide players who have no usage history'],
  ['ติ๊กจ่ายเงินเมื่อสมาชิกชำระแล้ว ระบบจะนำไปคำนวณยอดจ่ายแล้วและค้างจ่าย', 'Mark players as paid so collected and unpaid totals are calculated'],
  ['ดูค่าใช้จ่ายรายคนจากค่าเข้าสนาม ค่าใช้ลูกแบด และค่าใช้ session', 'Review each player cost from entry, shuttle, and session fees'],
  ['ใช้ปุ่มคัดลอกลิงก์สมาชิกหรือ QR ลิงก์สมาชิกให้ผู้เล่นดูค่าใช้จ่ายเอง', 'Use the player link or QR so players can review their own costs'],
  ['เปิด/ปิดการแสดงสถานะจ่ายเงินในลิงก์แชร์ได้จากหน้านี้', 'Show or hide payment status on the shared link from this page'],
  ['ใช้คู่รักเพื่อบังคับให้สมาชิก 2 คนอยู่ทีมเดียวกันเสมอ', 'Use fixed pairs to keep two players on the same team'],
  ['เปิดคูปองระดับมือ/สิทธิ์สุ่ม แล้วเลือกคนที่พร้อมเล่นพร้อมระดับมือ', 'Enable skill coupons and random eligibility for players who are ready'],
  ['กดสุ่มคู่เพื่อให้ระบบจับคู่จากคนที่พร้อมและยังไม่อยู่ในคิวหรือในสนาม', 'Press Random to pair ready players who are not queued or playing'],
  ['ระบบให้คนที่เล่นน้อยกว่าได้โอกาสก่อน และจับคู่ระดับมือเดียวกันเป็นหลัก', 'The system prioritizes players with fewer games and matches the same skill level first'],
  ['ตรวจคู่ที่สุ่มได้ แล้วกดยืนยันเพื่อส่งเกมไปหน้า รอคิว หรือยกเลิกถ้ายังไม่ใช้', 'Review randomized pairs, then confirm them to the queue or cancel them'],
  ['เลือกสนามว่างให้แต่ละเกมก่อนเริ่มการแข่งขัน', 'Select an available court before starting each match'],
  ['กดเริ่มเพื่อย้ายเกมจากรอคิวไปหน้าแข่งอยู่', 'Press Start to move a queued match to the live board'],
  ['ถ้าเกมไม่เล่นแล้วให้กดยกเลิกคิว ระบบจะเก็บเป็นประวัติยกเลิก', 'Cancel an unused queued match; it will be retained as cancelled history'],
  ['ใช้ QR แสดงคิวเพื่อให้ผู้เล่นเปิดดูคิวและเกมที่กำลังแข่งจากมือถือ', 'Use the queue QR so players can view the queue and live matches on mobile'],
  ['ดูเกมที่กำลังเล่นพร้อมสนาม ทีม และจำนวนลูกแบด', 'View live matches with courts, teams, and shuttle counts'],
  ['กดเพิ่มลูกแบดทุกครั้งที่มีการเบิกลูกใหม่ ระบบจะบันทึกลำดับลูกแบด', 'Add a shuttle whenever a new one is used; the sequence is recorded'],
  ['กดจบเพื่อบันทึกผล ชนะทีม A, ชนะทีม B, เสมอ หรือไม่ระบุผล', 'Finish a match with Team A, Team B, draw, or no result'],
  ['ใส่หมายเหตุหลังจบเกมได้ เช่น จบการแข่งขัน หรือรายละเอียดเพิ่มเติม', 'Add a post-match note or other details'],
  ['ถ้าเกมต้องหยุดให้กดยกเลิกและใส่เหตุผล เช่น ผู้เล่นเจ็บหรือสนามไม่ว่าง', 'Cancel a stopped match and provide a reason, such as an injury or unavailable court'],
  ['ดูเกมที่จบแล้วและเกมที่ถูกยกเลิกทั้งหมด', 'View all completed and cancelled matches'],
  ['ตรวจสนาม เวลาเริ่ม เวลาจบ ลูกแบด ลำดับลูกแบด และหมายเหตุ', 'Review court, start and end times, shuttles, shuttle sequence, and notes'],
  ['ถ้า session ยังไม่ read-only สามารถแก้ผลย้อนหลังได้', 'Match results can be edited while the session is not read-only'],
  ['เมื่อ session read-only แล้ว ประวัติเปิดดูได้อย่างเดียว', 'History is view-only after the session becomes read-only'],
  ['ลิงก์สมาชิกใช้ให้ผู้เล่นดูรายชื่อ เกม ลูกแบด ค่าใช้จ่าย และสถานะจ่ายเงินถ้าเปิดไว้', 'The player link shows players, games, shuttles, costs, and payment status when enabled'],
  ['QR สมาชิกเหมาะสำหรับติดหน้าสนามให้สมาชิกสแกนดูค่าใช้จ่ายเอง', 'The player QR can be displayed at the venue for players to scan'],
  ['QR คิวเหมาะสำหรับแสดงคิวรอและเกมที่กำลังเล่นแบบอ่านอย่างเดียว', 'The queue QR provides a view-only queue and live match display'],
  ['ผู้เล่นที่เปิดลิงก์แชร์ไม่ต้อง login และไม่สามารถแก้ข้อมูล session ได้', 'Shared-link viewers do not need to log in and cannot edit the session'],
  ['session ที่ครบ 3 วันจะเปิดดูย้อนหลังได้อย่างเดียว', 'A session becomes view-only after three days'],
  ['session ที่สร้างเกิน 1 วันและ active players ทุกคนจ่ายครบแล้วจะเปิดดูอย่างเดียว', 'A session older than one day becomes view-only when all active players have paid'],
  ['เมื่อ read-only แล้วจะเพิ่มสมาชิก แก้สมาชิก จัดคู่ ตั้งค่า หรือบันทึกเกมเพิ่มไม่ได้', 'Read-only sessions cannot add or edit players, pair teams, change settings, or record games'],
  ['ถ้าต้องจัดเล่นต่อ ให้กลับไปหน้า admin dashboard แล้วสร้าง session ใหม่', 'To continue playing, return to the admin dashboard and create a new session'],
  ['LiveShare ใช้ค่าชั่วโมงเป็นหลัก และคิดค่าสนามต่อชั่วโมงแทนค่าเข้าสนามต่อคน', 'LiveShare uses hourly pricing and a court fee per hour instead of an entry fee'],
  ['ตั้งค่าสนามต่อชั่วโมงให้ตรงกับราคาจริงของสนาม', 'Set the hourly court fee to the actual venue price'],
  ['ตั้งค่าลูกแบดเพื่อใช้คำนวณจากลูกแบดรายชั่วโมงในหน้า ชั่วโมงเล่น', 'Set the shuttle fee for hourly shuttle usage on the Playing hours page'],
  ['ใส่ค่าใช้ session ถ้ามีค่าใช้จ่ายกลางเพิ่มเติม', 'Enter a session fee for any additional shared cost'],
  ['ตั้งชื่อสนามให้ตรงกับสนามจริง เพื่อให้ติ๊กชั่วโมงสนามได้ถูกต้อง', 'Use the actual court names so hourly court usage can be checked correctly'],
  ['ลูกแบดตอนเริ่มเกมถูกปิดสำหรับ LiveShare เพราะลูกแบดต้องกรอกตามชั่วโมงเล่น', 'The initial shuttle is disabled in LiveShare because shuttles are entered by hour'],
  ['เพิ่มสมาชิกที่มาร่วมเล่นทั้งหมดก่อนบันทึกชั่วโมง', 'Add every participating player before recording hours'],
  ['ติ๊กจ่ายเงินเมื่อสมาชิกชำระแล้ว เพื่อให้ dashboard แยกจ่ายแล้วและค้างจ่าย', 'Mark paid players so the dashboard separates collected and unpaid amounts'],
  ['ค่าใช้จ่ายรายคนจะมาจากชั่วโมงที่สมาชิกถูกติ๊กในหน้า ชั่วโมงเล่น', 'Each player cost comes from their checked hours on the Playing hours page'],
  ['ใช้ลิงก์สมาชิกหรือ QR สมาชิกให้ผู้เล่นดูยอดค่าใช้จ่ายและสถานะจ่ายเงิน', 'Use the player link or QR to share costs and payment status'],
  ['ถ้าเปิดแสดงสถานะจ่ายเงิน ผู้เล่นจะเห็นว่าจ่ายแล้วหรือค้างจ่ายในหน้าที่แชร์', 'When payment status is enabled, the shared page shows paid or unpaid'],
  ['ในส่วนสนามรายชั่วโมง ให้ติ๊กสนามที่ถูกใช้งานจริงในแต่ละชั่วโมง', 'In Courts by hour, check each court actually used during that hour'],
  ['ในส่วนลูกแบดรายชั่วโมง ให้ใส่จำนวนลูกแบดที่ใช้จริงของชั่วโมงนั้น', 'In Shuttles by hour, enter the actual shuttle count for each hour'],
  ['ในส่วนสมาชิกรายชั่วโมง ให้ติ๊กสมาชิกที่เล่นในชั่วโมงนั้นเท่านั้น', 'In Players by hour, check only the players who played during that hour'],
  ['ถ้ามีชั่วโมงเพิ่ม ให้กด + ชั่วโมง เพื่อเพิ่มคอลัมน์ชั่วโมงถัดไป', 'Use + Hour to add the next hour column'],
  ['หลังแก้ข้อมูลสนาม สมาชิก หรือลูกแบด ให้กดบันทึกทุกครั้งเพื่อบันทึก', 'Press Save after changing courts, players, or shuttles'],
  ['ระบบคำนวณแยกทีละชั่วโมง ไม่ใช่เอายอดรวมทั้งวันมาหารรวมกัน', 'Costs are calculated separately for each hour, not by splitting the whole-day total'],
  ['ค่าใช้จ่ายของชั่วโมงหนึ่ง = จำนวนสนามที่ติ๊กในชั่วโมงนั้น x ค่าสนามต่อชั่วโมง', 'Hourly cost equals checked courts multiplied by the hourly court fee'],
  ['บวกค่าลูกแบดของชั่วโมงนั้น = จำนวนลูกแบด x ค่าลูกแบด', 'Add hourly shuttle cost: shuttle quantity multiplied by shuttle fee'],
  ['ยอดของชั่วโมงนั้นจะหารเฉลี่ยเฉพาะสมาชิกที่ถูกติ๊กในชั่วโมงเดียวกัน', 'Each hourly total is split only among players checked for that hour'],
  ['ถ้าสมาชิกไม่ได้ถูกติ๊กในชั่วโมงใด จะไม่ถูกคิดค่าใช้จ่ายของชั่วโมงนั้น', 'A player is not charged for hours in which they are not checked'],
  ['แดชบอร์ดแสดงชั่วโมงสนาม ชั่วโมงผู้เล่น ค่าคอร์ด/ค่าสนาม ค่าลูกแบด และยอดรวม', 'The dashboard shows court hours, player hours, court cost, shuttle cost, and total'],
  ['ยอดรายรับรวมมาจากค่าใช้จ่ายที่คำนวณตามชั่วโมงเล่น', 'Total revenue comes from hourly player cost calculations'],
  ['ยอดจ่ายแล้วรวมจากสมาชิกที่ติ๊กจ่ายเงินแล้ว', 'Collected revenue includes players marked as paid'],
  ['ยอดค้างจ่ายคือส่วนที่ยังไม่ถูกติ๊กจ่ายเงิน', 'Unpaid revenue is the amount not yet marked as paid'],
  ['ใช้หน้านี้ตรวจภาพรวมก่อนแจ้งยอดหรือปิด session', 'Review this page before sharing totals or closing the session'],
  ['LiveShare ใช้ประวัติเป็นพื้นที่ดูข้อมูลย้อนหลังของ session', 'LiveShare history provides retrospective session information'],
  ['ลิงก์สมาชิกและ QR สมาชิกใช้ให้ผู้เล่นตรวจยอดค่าใช้จ่ายรายคน', 'The player link and QR let players review their individual costs'],
  ['ผู้เล่นเปิดลิงก์ได้โดยไม่ต้อง login และแก้ข้อมูลไม่ได้', 'Players can open the link without logging in and cannot edit data'],
  ['ถ้ามีการแก้ชั่วโมงเล่น ให้กดบันทึกแล้วให้ผู้เล่นรีเฟรช หน้าที่แชร์เพื่อดูยอดล่าสุด', 'After changing hours, save and ask players to refresh the shared page'],
  ['LiveShare ใช้เงื่อนไข read-only เหมือน LiveMatch', 'LiveShare uses the same read-only rules as LiveMatch'],
  ['ครบ 3 วันจะเปิดดูย้อนหลังได้อย่างเดียว', 'After three days the session is view-only'],
  ['สร้างเกิน 1 วันและ active players ทุกคนจ่ายครบแล้ว จะเปิดดูอย่างเดียว', 'After one day the session is view-only when all active players have paid'],
  ['เมื่อเปิดดูได้อย่างเดียว จะไม่สามารถแก้ไขหรือบันทึกชั่วโมงเล่นได้', 'All hourly controls and Save are disabled in read-only mode'],
  ['ถ้าจะเล่นต่อหรือแก้รอบใหม่ ให้สร้าง session ใหม่', 'Create a new session to continue or start another round'],
  ['ติดต่อแอดมิน / แจ้งปัญหา', 'Contact admin / Report a problem'],
  ['ติดต่อแอดมิน', 'Contact admin'],
  ['แจ้งปัญหา', 'Reported issues'],
  ['แจ้งปัญหาการใช้งาน', 'Report a problem'],
  ['แจ้งรายละเอียดและช่องทางติดต่อกลับ ทีมงานจะตรวจสอบให้เร็วที่สุด', 'Describe the problem and how to contact you. Our team will review it as soon as possible.'],
  ['ส่งรายการสำเร็จ', 'Report submitted'],
  ['เลขรายการ:', 'Issue ID:'],
  ['ปิดหน้าต่าง', 'Close window'],
  ['ชื่อปัญหา', 'Problem title'],
  ['สรุปปัญหาที่พบ', 'Briefly describe the problem'],
  ['รายละเอียด', 'Details'],
  ['เกิดอะไรขึ้น อยู่หน้าไหน และลองแก้ไขอย่างไรแล้ว', 'What happened, on which page, and what have you already tried?'],
  ['ติดต่อกลับ', 'Contact information'],
  ['LINE, Facebook, เบอร์โทร หรืออีเมล', 'LINE, Facebook, phone number, or email'],
  ['รูปประกอบ', 'Attachments'],
  ['เลือกรูป JPG, PNG หรือ WebP', 'Choose JPG, PNG, or WebP images'],
  ['สูงสุด 5 รูป รูปละไม่เกิน 3MB', 'Up to 5 images, 3MB each'],
  ['รูปประกอบปัญหา', 'Problem attachment'],
  ['ลบรูป', 'Remove image'],
  ['กำลังส่ง...', 'Sending...'],
  ['ส่งรายการแจ้งปัญหา', 'Submit problem report'],
  ['แนบรูปได้สูงสุด 5 รูป', 'You can attach up to 5 images'],
  ['รองรับเฉพาะรูป JPG, PNG และ WebP', 'Only JPG, PNG, and WebP images are supported'],
  ['รูปแต่ละไฟล์ต้องมีขนาดไม่เกิน 3MB', 'Each image must be no larger than 3MB'],
  ['กรุณากรอกชื่อปัญหา รายละเอียด และช่องทางติดต่อกลับ', 'Enter a problem title, details, and contact information'],
  ['ส่งรายการแจ้งปัญหาไม่สำเร็จ', 'Could not submit the problem report'],
  ['ตรวจรายละเอียด รูปประกอบ และช่องทางติดต่อกลับ', 'Review details, attachments, and contact information'],
  ['ทุกสถานะ', 'All statuses'],
  ['ใหม่', 'New'],
  ['กำลังตรวจสอบ', 'In progress'],
  ['แก้ไขแล้ว', 'Resolved'],
  ['ค้นหาเลขรายการ ชื่อปัญหา หรือติดต่อกลับ', 'Search issue ID, title, or contact'],
  ['ค้นหา', 'Search'],
  ['ไม่พบรายการแจ้งปัญหา', 'No problem reports found'],
  ['รายละเอียดแจ้งปัญหา', 'Problem report details'],
  ['บันทึกข้อความตอบกลับ', 'Response note'],
  ['บันทึกคำตอบหรือแนวทางแก้ไข แล้วติดต่อผู้แจ้งผ่านช่องทางที่ให้มา', 'Record the response or solution, then contact the reporter using the provided channel'],
  ['บันทึกรายการแจ้งปัญหาแล้ว', 'Problem report saved'],
  ['บันทึกรายการแจ้งปัญหาไม่สำเร็จ', 'Could not save the problem report'],
  ['รายการซื้อ', 'Purchases'],
  ['แพ็กเกจ coin', 'Coin packages'],
  ['สมาชิก admin', 'Admin users'],
  ['ภาพรวม', 'Overview'],
  ['รายการซื้อ coin', 'Coin purchases'],
  ['รายการ', 'items'],
  ['จำนวนรายการซื้อต่อหน้า', 'Purchases per page'],
  ['10 รายการ', '10 items'],
  ['20 รายการ', '20 items'],
  ['50 รายการ', '50 items'],
  ['User ทั้งหมด', 'All users'],
  ['เลือก User ก่อน', 'Select a user first'],
  ['Match ทั้งหมด', 'All matches'],
  ['กรอง', 'Filter'],
  ['เกม ', 'Game '],
  ['แจ้ง backoffice เมื่อมีรายการซื้อ coin หรือรายการแจ้งปัญหาใหม่ ผ่าน Telegram Bot', 'Notify Backoffice via Telegram when a new coin purchase or problem report is submitted'],
  ['Export Excel', 'Export Excel'],
  ['กำลังสร้าง Excel...', 'Creating Excel...'],
  ['สร้างไฟล์ Excel ไม่สำเร็จ', 'Could not create the Excel file'],
  ['ประวัติการแข่งขัน', 'Match history'],
  ['session นี้ครบ 3 วันแล้ว เปิดดูย้อนหลังได้', 'This session is three days old and is now view-only'],
  ['session นี้ชำระครบและเกิน 1 วันแล้ว เปิดดูย้อนหลังได้', 'This session is fully paid and older than one day, so it is now view-only'],
  ['โปรเปิดตัว 49 coin', 'Launch offer: 49 coins'],
  ['โปรแกรมจัด session แบด ที่ช่วยให้แอดมินเหนื่อยน้อยลง', 'Badminton session management that makes organizing easier'],
  ['LiveMatch ช่วยรับสมาชิก สุ่มคู่ จัดคิว บันทึกผล และสรุปค่าใช้จ่ายให้ครบในหน้าจอเดียว เหมาะกับก๊วนแบดและสนามที่ต้องการจัดรอบให้แฟร์และไว', 'LiveMatch handles player registration, pairing, queues, results, and cost summaries in one place for fair and efficient badminton sessions.'],
  ['ช่วงเปิดโปรแกรม', 'Launch period'],
  ['สร้าง liveMatch session ได้ในราคาพิเศษ', 'Create a LiveMatch session at a special price'],
  ['ของดีของโปรแกรม', 'Why LiveMatch'],
  ['จบงานใน flow เดียว', 'Complete everything in one flow'],
  ['ไม่ต้องแยกจดชื่อ คิว เกม และเงินหลายที่', 'No need to track players, queues, games, and payments in separate places'],
  ['สุ่มคู่แบดแบบบาลานซ์ตามระดับมือและจำนวนเกม', 'Balance pairings by skill level and game count'],
  ['จัดคิว เริ่มเกม จบเกม และบันทึกประวัติในที่เดียว', 'Queue, start, finish, and record matches in one place'],
  ['คิดค่าใช้จ่ายรายคนจากค่าสนาม ลูกแบด และค่า session', 'Calculate individual costs from court, shuttle, and session fees'],
  ['มีหน้าแชร์ QR ให้สมาชิกดูคิวและค่าใช้จ่ายเอง', 'Share QR pages for players to view queues and costs'],
  ['เริ่มใช้งาน LiveMatch', 'Get started with LiveMatch'],
  ['สมัคร ยืนยันอีเมล แล้วเข้า Admin dashboard เพื่อสร้าง session ด้วย coin', 'Register, verify your email, and open the Admin dashboard to create sessions with coins'],
  ['เข้าสู่ระบบ', 'Sign in'],
  ['สมัครสมาชิก', 'Register'],
  ['ลืมรหัสผ่าน', 'Forgot password'],
  ['ชื่อผู้ดูแล', 'Admin name'],
  ['อย่างน้อย 8 ตัวอักษร', 'At least 8 characters'],
  ['กำลังเข้าสู่ระบบ', 'Signing in...'],
  ['สมัครและส่ง verify email', 'Register and send verification email'],
  ['กำลังสมัคร', 'Registering...'],
  ['ส่งอีเมลรีเซ็ตรหัสผ่าน', 'Send password reset email'],
  ['กำลังส่งอีเมล', 'Sending email...'],
  ['ตั้งรหัสผ่านใหม่', 'Set new password'],
  ['กำลังรีเซ็ต', 'Resetting...'],
  ['สร้าง session', 'Create session'],
  ['สร้าง LiveMatch', 'Create LiveMatch'],
  ['สร้าง LiveShare', 'Create LiveShare'],
  ['ชื่อ session', 'Session name'],
  ['Coin ที่เหลือ', 'Remaining coins'],
  ['coin ไม่พอ', 'Insufficient coins'],
  ['ยังไม่ได้ตั้งราคา coin', 'Coin price has not been configured'],
  ['ซื้อ coin', 'Buy coins'],
  ['ประวัติ coin', 'Coin history'],
  ['แพ็กเกจที่เลือก', 'Selected package'],
  ['อัปโหลดสลิป', 'Upload payment slip'],
  ['เปิดใช้งาน', 'Enabled'],
  ['ปิดใช้งาน', 'Disabled'],
  ['ขีดจำกัดการตรวจต่อเดือน', 'Monthly verification limit'],
  ['ทดสอบและรีเฟรชโควตา', 'Test connection and refresh quota'],
  ['บันทึก Auto Slip', 'Save Auto Slip'],
  ['ตรวจสลิปก่อนเติม coin อัตโนมัติ หากตรวจไม่ผ่านจะส่งเข้าคิวตรวจแบบเดิม', 'Verify slips before automatically adding coins. Failed checks go to the existing manual review queue.'],
  ['Auto Slip ตรวจสอบผ่าน เติม coin สำเร็จ', 'Auto Slip verified. Coins added successfully.'],
  ['ส่งรายการแล้ว รอ backoffice ตรวจสอบ', 'Submitted. Waiting for Backoffice review.'],
  ['กำลังตรวจสอบการเชื่อมต่อ...', 'Checking Auto Slip connection...'],
  ['เชื่อมต่อ Auto Slip สำเร็จ', 'Auto Slip connected successfully'],
  ['เชื่อมต่อ Auto Slip ไม่สำเร็จ', 'Could not connect to Auto Slip'],
  ['ส่งตรวจสอบ', 'Submit for review'],
  ['ส่งรายการซื้อแล้ว รอ backoffice ตรวจสอบ', 'Purchase submitted and awaiting Backoffice review'],
  ['ยังไม่มีรายการซื้อ coin', 'No coin purchases yet'],
  ['คงเหลือ', 'Balance'],
  ['Backoffice', 'Backoffice'],
  ['LiveMatch Admin Members', 'LiveMatch administration'],
  ['ดูสมาชิก admin ตั้งราคา session โปรโมชัน coin และตรวจรายการซื้อ coin', 'Manage admin users, session pricing, coin promotions, and coin purchases'],
  ['เข้าสู่หลังบ้าน', 'Open Backoffice'],
  ['กำลังตรวจสอบ', 'Checking...'],
  ['ราคา session', 'Session pricing'],
  ['บันทึกราคา', 'Save pricing'],
  ['Telegram notification', 'Telegram notifications'],
  ['ตั้งค่า Telegram webhook', 'Set Telegram webhook'],
  ['ตั้งค่า Telegram webhook สำเร็จ', 'Telegram webhook configured'],
  ['ตั้งค่า Telegram webhook ไม่สำเร็จ', 'Could not configure Telegram webhook'],
  ['อัปโหลด QR รับเงิน', 'Upload payment QR'],
  ['เพิ่มแพ็กเกจ', 'Add package'],
  ['แพ็กเกจใหม่', 'New package'],
  ['ราคา', 'Price'],
  ['โบนัส', 'Bonus'],
  ['เปิดใช้งาน', 'Active'],
  ['ปิดใช้งาน', 'Inactive'],
  ['ลบแพ็กเกจ', 'Remove package'],
  ['บันทึกโปรโมชัน', 'Save promotions'],
  ['อนุมัติ', 'Approve'],
  ['ไม่อนุมัติ', 'Reject'],
  ['อนุมัติแล้ว', 'Approved'],
  ['ไม่อนุมัติแล้ว', 'Rejected'],
  ['รอตรวจสอบ', 'Pending review'],
  ['ดูรูปใหญ่', 'View full image'],
  ['สลิปชำระเงิน', 'Payment slip'],
  ['ดู', 'View'],
  ['สมัครเมื่อ', 'Registered'],
  ['Session ของ admin นี้', 'Sessions for this admin'],
  ['ยังไม่มี admin user', 'No admin users yet'],
  ['ปรับ coin', 'Adjust coins'],
  ['จำนวน coin', 'Coin amount'],
  ['หมายเหตุ', 'Note'],
  ['เพิ่ม/หัก coin manual', 'Manual coin adjustment'],
  ['บันทึกทุก action ที่เกี่ยวกับเงินและ coin เพื่อใช้ตรวจสอบย้อนหลัง', 'Audit actions related to money and coins'],
  ['Activity log', 'Activity log'],
  ['เปิดดูย้อนหลังได้', 'Available for retrospective viewing'],
  ['สร้าง session ใหม่', 'Create a new session'],
  ['กำลังโหลดข้อมูลล่าสุด...', 'Loading the latest data...'],
  ['ปิด', 'Close'],
  ['บันทึก', 'Save']
]

const thToEn = new Map(phrases)
// Match translates explicit interface labels at render time, never whole DOM nodes.
// Keep the legacy translator separate for surfaces that still use it.
export function uiText(label) {
  if (!isEnglish() || typeof label !== 'string') return label
  if (label.startsWith('คะแนนเซตที่ ') || label.startsWith('กรุณากรอกคะแนนเซตที่ ')) {
    return label.replace(/^กรุณากรอกคะแนนเซตที่ (\d+) ให้ครบ$/, 'Enter both scores for set $1.')
      .replace(/^คะแนนเซตที่ (\d+) ต้องเป็นจำนวนเต็ม 0–99$/, 'Set $1 scores must be integers from 0 to 99.')
      .replace(/^คะแนนเซตที่ (\d+) ห้ามเท่ากัน$/, 'Set $1 cannot end in a tie.')
  }
  if (/^\d+–\d+ เซต$/.test(label)) return label.replace('เซต', 'sets')
  return Object.prototype.hasOwnProperty.call(matchPhrases, label) ? matchPhrases[label] : thToEn.get(label) ?? label
}

export function courtText(court) {
  return isEnglish() && typeof court === 'string' ? court.replace(/^สนาม\s*(\d+)$/, 'Court $1') : court
}
const enToTh = new Map(phrases.map(([th, en]) => [en, th]))

function phraseMap() {
  return language.value === 'en' ? thToEn : enToTh
}

function translateString(value) {
  if (!value || !value.trim()) return value
  let next = value
  const map = phraseMap()
  const exact = map.get(next.trim())
  if (exact) return value.replace(next.trim(), exact)
  const translatedPhrases = new Set(map.values())
  if (translatedPhrases.has(next.trim())) return value
  const entries = [...map.entries()].sort((a, b) => b[0].length - a[0].length)
  for (const [from, to] of entries) {
    if (from !== to && next.includes(to)) continue
    next = next.split(from).join(to)
  }
  return next
}

export function translateText(value) {
  return translateString(value)
}

function translateNode(node) {
  if (node.nodeType === Node.TEXT_NODE) {
    const translated = translateString(node.nodeValue)
    if (translated !== node.nodeValue) node.nodeValue = translated
    return
  }
  if (node.nodeType !== Node.ELEMENT_NODE) return
  if (node.hasAttribute('data-i18n-ignore') || node.closest?.('[data-i18n-ignore]')) return
  const tag = node.tagName
  if (tag === 'SCRIPT' || tag === 'STYLE') return
  for (const attribute of ['placeholder', 'title', 'aria-label']) {
    if (node.hasAttribute(attribute)) {
      const value = node.getAttribute(attribute)
      const translated = translateString(value)
      if (translated !== value) node.setAttribute(attribute, translated)
    }
  }
  for (const child of node.childNodes) translateNode(child)
}

export function installDomTranslator(rootGetter) {
  document.documentElement.lang = language.value
  const translateRoot = () => {
    const root = rootGetter()
    if (!root) return
    translateNode(root)
  }
  nextTick(translateRoot)
  const stop = watch(language, () => {
    document.documentElement.lang = language.value
    nextTick(translateRoot)
  })
  return stop
}
