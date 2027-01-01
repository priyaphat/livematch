<script setup>
import { uiText, t } from '../i18n'
import { computed } from 'vue'
import { BookOpen, CheckCircle2, Clock3, History, ListChecks, Play, Settings, Share2, Shuffle, Users } from '@lucide/vue'

const props = defineProps([
  'state',
  'isLiveShare'
])

const steps = computed(() => {
  const settings = {
    title: t("ตั้งค่าก่อนเริ่ม", "Session settings"), icon: Settings,
    description: t("กำหนดราคา สนาม และกติกาก่อนจัดเกมแรก", "Set charges, courts and pairing rules before the first game."),
    points: [
      t("ตรวจชื่อสนาม จำนวนสนาม ค่าเข้า และราคาลูกก่อนเพิ่มผู้เล่น ระบุค่าใช้จ่ายส่วนกลางถ้ามี", "Check court names, court count, entry fees and shuttle prices. Include any shared session costs."),
      t("เลือกระดับมือและกติกาข้ามระดับ ตรวจการนับลูกแรกกับสถานะผู้เล่นหลังจบเกม", "Choose skill levels and cross-level rules. Check the first shuttle and post-game readiness settings.")
    ]
  }
  const players = {
    title: t("สมาชิกและการรับเงิน", "Players and payments"), icon: Users,
    description: t("เพิ่มผู้เล่น ตรวจค่าใช้จ่าย และรับเงินรายคน", "Register players, check individual balances and take payments."),
    points: [
      t("พิมพ์ชื่อหรือเบอร์โทร เลือกสมาชิกที่ตรงกันแล้วกด “เพิ่ม” หากเปิดรับขาจรจะเพิ่มด้วยชื่อใหม่ได้", "Search by name or phone, select the correct member and choose Add. New names are allowed when guest entry is enabled."),
      t("กดลูกศรข้างชื่อเพื่อตรวจประเภทสมาชิก สถิติ และยอดที่รับแล้ว", "Expand the row beside the name to review membership, results and previous payments."),
      t("กด “ชำระเงิน” ตรวจยอดและเลือกวิธีรับเงิน กด “ชำระ” แล้วยืนยันเมื่อได้รับเงินจริง", "Open payment details, check the balance and payment method, then choose Pay. Confirm only after receiving payment."),
      t("ถ้าเล่นต่อ ให้กด “กลับมาเล่น” แล้วยืนยัน ยอดเดิมยังอยู่ หากเกิดค่าใช้จ่ายใหม่ให้กด “ชำระยอดเพิ่ม”", "Confirm Rejoin to keep earlier payments and collect only additional charges."),
      t("หากผู้เล่นไม่ได้เล่นและมีปุ่ม “ถอนตัว” ให้ตรวจชื่อก่อนยืนยันถอนตัวโดยไม่คิดเงิน", "If the player did not play and Withdraw is available, verify the name before confirming withdrawal at no charge.")
    ]
  }
  const pair = {
    title: t("จัดคู่", "Match setup"), icon: Shuffle,
    description: t("กำหนดคนที่พร้อมเล่นและตรวจทีมก่อนส่งเข้าคิว", "Choose available players and review teams before queuing them."),
    points: [
      t("กดจับคู่ เลือกสองชื่อแล้วสร้างคู่เพื่อให้อยู่ทีมเดียวกัน ใช้ปุ่มลบคู่เมื่อต้องการแยก", "Open Pairs, choose two players and create a pair to keep them together. Remove the pair to separate them."),
      t("เปิดคูปองระดับมือ เลือกระดับให้คนว่างหรือเลือกยังไม่พร้อม การเปลี่ยนมีผลทันทีทั้งคู่", "Open skill passes to set a level or mark available players as not ready. Changes affect both partners immediately."),
      t("กดสุ่มคู่ หรือสร้างทีมเองแบบ 1 ต่อ 1 หรือ 2 ต่อ 2 เลือกระดับเกม ตรวจคู่รอยืนยัน แล้วกดยืนยันเพื่อส่งเข้ารอคิว", "Draw automatically or build singles or doubles teams and select the game level. Review pending teams and confirm to queue the game.")
    ]
  }
  const queue = {
    title: t("รอคิว", "Queue"), icon: ListChecks,
    description: t("กำหนดสนาม เรียกผู้เล่น และเริ่มเกมที่ยืนยันแล้ว", "Assign a free court, announce players and start confirmed games."),
    points: [
      t("ตรวจเลขเกมและชื่อทั้งสองทีม ถ้าไม่พบเกม ให้กลับไปกดยืนยันคู่ที่เมนู “จัดคู่”", "Check the game number and both teams. If the game is missing, confirm it in Pairing first."),
      t("กด “เลือกสนาม” แล้วเลือกสนามว่าง ถ้าขึ้น “สนามเต็ม” ให้รอจนมีสนามว่าง", "Select a free court. If all courts are occupied, wait for a court to become available."),
      t("ถ้าต้องการเรียกผู้เล่น ให้กด “ประกาศชื่อ” หลังเลือกสนาม เกมจะยังอยู่ในคิวจนกดเริ่ม", "To call the players, choose Announce after selecting a court. The game remains queued until you start it."),
      t("กด “เริ่ม” หากเปิดใช้ยี่ห้อเดียวและมีลูกพร้อม เกมจะเริ่มทันที หากขึ้นหน้าต่างเลือกยี่ห้อ ให้เลือกลูกที่มีพร้อมแล้วกด “เริ่มเกม”", "Press Start. A single active, available brand starts directly. If prompted, select an available brand and confirm Start game."),
      t("ตรวจว่าเกมย้ายไป “แข่งอยู่” หากต้องการนำเกมออกก่อนเริ่ม ให้กด “ยกเลิกคิว”", "Check Live board for the game. To remove a game before starting, choose Cancel queue.")
    ]
  }
  const live = {
    title: t("แข่งอยู่", "Live games"), icon: Play,
    description: t("บันทึกลูกที่ใช้จริงและปิดเกมเพื่อคืนสนามให้คิวถัดไป", "Track shuttles and finish games to free courts for the next group."),
    points: [
      t("เลือกเกมตามเลขสนาม ตรวจจำนวนลูกที่ระบบนับไว้แล้วก่อนเบิกเพิ่ม", "Find the game by court and check how many shuttles have already been recorded."),
      t("กด “เพิ่มลูก” เมื่อเบิกลูกใหม่ ตรวจยี่ห้อและยืนยันตามหน้าจอ ตรวจลำดับลูกหลังบันทึก", "Choose Add shuttle when issuing another one. Verify the brand, confirm as prompted and check the sequence."),
      t("กด “จบ” เมื่อตีเสร็จ ตรวจผลและหมายเหตุก่อนบันทึก หากต้องหยุดเกมกลางคันให้ใช้ “ยกเลิก” และตรวจการคืนลูกก่อนยืนยัน", "Choose Finish after play and check the result and notes before saving. If play stops early, cancel and check shuttle returns before confirming."),
      t("เปิด “ประวัติ” ตรวจผล แล้วตรวจว่าสนามกลับมาว่างที่ “รอคิว”", "Verify the result in History and check the released court in Queue.")
    ]
  }
  const history = {
    title: t("ประวัติ", "History"), icon: History,
    description: t("ตรวจผลย้อนหลัง แก้คะแนนตามสิทธิ์ และตรวจบิล", "Review past games, correct eligible results and inspect receipts."),
    points: [
      t("ค้นหาชื่อ กดแถวเกมเพื่อดูเวลา คะแนนรายเซต ลำดับลูก และหมายเหตุ", "Search by player and expand a game to see times, set scores, shuttle sequence and notes."),
      t("ถ้ามีคะแนนแล้วใช้แก้คะแนน หากยังไม่มีให้เลือกผลหรือเพิ่มคะแนน เกมยกเลิกแก้ผลไม่ได้", "Edit existing scores with Edit score. Otherwise choose a result or add scores. Cancelled results are locked."),
      t("เปิดแท็บการชำระเงิน กดรายการเพื่อตรวจเวลา ช่องทาง ยอดรับ และรายละเอียดบิล", "Open Payments and select a transaction to check the time, method, amount and bill details.")
    ]
  }
  const share = {
    title: t("แชร์รายชื่อและคิว", "Share players and queue"), icon: Share2,
    description: t("ให้ผู้เล่นดูยอดเงินและติดตามคิวผ่านลิงก์หรือ QR", "Let players follow the queue and check their charges without admin access."),
    points: [
      t("ที่เมนู “สมาชิก” เลือกว่าจะเปิดเผยสถานะจ่ายเงินและยอดรวมหรือไม่", "In Players, choose whether to show payment status and totals."),
      t("กด “คัดลอกลิงก์สมาชิก” หรือ “QR ลิงก์สมาชิก” ตรวจชื่อรอบก่อนส่งให้ผู้เล่น หลังแก้ยอดให้ผู้เล่นรีเฟรช", "Copy the player link or display its QR code. Verify the session before sharing. Ask players to refresh after corrections."),
      t("สำหรับ QR คิว ไปที่ “รอคิว” แล้วกด “QR แสดงคิว” เปิด “Fade รายชื่อคนรอจับคู่” หากต้องการให้จอคิวแสดงผู้เล่นที่รอจัดคู่ด้วย", "For the queue QR code, open Queue and select its QR button. Enable the waiting list option to show players awaiting pairing.")
    ]
  }
  const close = {
    title: t("ปิดรอบและดูย้อนหลัง (read-only)", "Closing and read-only access"), icon: CheckCircle2,
    description: t("แยกข้อมูลรอบที่จบแล้วออกจากรอบใหม่", "Keep completed sessions separate from new ones."),
    points: [
      t("ตรวจยอดค้างและประวัติให้ครบก่อนปิดรอบ เมื่อระบบแสดงว่าอ่านอย่างเดียวจะบันทึกการเปลี่ยนแปลงไม่ได้", "Check balances and history before closing. When read-only mode is shown, changes cannot be saved."),
      t("หากเริ่มเล่นรอบใหม่ ให้สร้าง Session ใหม่จากแดชบอร์ด", "Start the next session from the dashboard.")
    ]
  }
  const rates = {
    title: t("ตั้งค่าราคา", "Hourly rates"), icon: Settings,
    description: t("กำหนดอัตราสำหรับคิดค่าเล่นรายชั่วโมง", "Set the rates used to split each hour of play."),
    points: [
      t("ตั้งค่าสนามต่อชั่วโมง ราคาลูกแบด และจำนวนสนามให้ตรงกับรอบนี้", "Set the hourly court rate, shuttle price and court count for this session."),
      t("ตรวจค่าใช้จ่ายส่วนกลางก่อนลงเวลาเล่น", "Check shared session charges before recording attendance.")
    ]
  }
  const hours = {
    title: t("ชั่วโมงเล่น", "Playing hours"), icon: Clock3,
    description: t("ระบุว่าใครเล่นช่วงไหน ใช้กี่สนามและกี่ลูก", "Record attendance, courts and shuttles for each hour."),
    points: [
      t("กด + ชั่วโมง เพื่อเพิ่มช่วงเวลา เลือกสนามที่ใช้และใส่จำนวนลูกของชั่วโมงนั้น", "Use + Hour to add a period. Select courts used and enter that hour’s shuttle count."),
      t("ติ๊กเฉพาะคนที่เล่นในแต่ละชั่วโมง กดบันทึกทุกครั้งที่แก้ แล้วตรวจยอดรายคน", "Select only those present in each hour. Save after every change and review individual totals.")
    ]
  }
  const split = {
    title: t("วิธีหารค่าใช้จ่าย", "Cost sharing"), icon: ListChecks,
    description: t("ตรวจวิธีคิดยอดรายคนจากช่วงเวลาที่ลงเล่นจริง", "Check individual charges based on actual attendance."),
    points: [
      t("ระบบคำนวณแยกทีละชั่วโมง รวมค่าสนามที่ใช้กับค่าลูก แล้วหารเฉพาะผู้เล่นที่ติ๊กไว้ในชั่วโมงนั้น", "Each hour is calculated separately. Court and shuttle costs are divided among the players selected for that hour."),
      t("ตัวอย่าง ค่าสนาม 120 บาท ลูกแบดรวม 80 บาท เล่น 4 คน จะได้คนละ 50 บาทก่อนรวมค่าอื่น", "For example, a court costing ฿120 plus ฿80 in shuttles split four ways costs ฿50 each before other charges.")
    ]
  }
  const dashboard = {
    title: t("แดชบอร์ดและค่าใช้จ่าย", "Dashboard and costs"), icon: CheckCircle2,
    description: t("ดูภาพรวมของรอบนี้และตรวจยอดที่ยังค้างรับ", "Review attendance and outstanding balances for the current session."),
    points: [
      t("ตรวจชื่อรอบและจำนวนผู้เล่นให้ตรงกับรายชื่อที่มาสนาม", "Check the session name and player count against actual attendance."),
      t("ตรวจจำนวนเกมและลูกที่ใช้ หากคิดแบบรายชั่วโมงให้เทียบชั่วโมงสนามกับชั่วโมงผู้เล่น", "Review games and shuttle usage. For hourly sessions compare court hours and player hours."),
      t("เทียบยอดที่รับแล้วกับยอดค้าง หากไม่ตรงให้ตรวจยอดรายคนที่ “สมาชิก” และเปิดบิลที่ “ประวัติ”", "Compare receipts with outstanding amounts. Check Players for individual charges and History for bills.")
    ]
  }

  return props.isLiveShare
    ? [dashboard, rates, players, hours, split, pair, queue, live, history, share, close]
    : [dashboard, settings, players, pair, queue, live, history, share, close]
})
const title = computed(() => props.isLiveShare ? 'วิธีใช้ LiveShare' : 'วิธีใช้ LiveMatch')
const subtitle = computed(() => props.isLiveShare
  ? 'คู่มือสำหรับคิดค่าใช้จ่ายแบบรายชั่วโมง แยกสนาม สมาชิก และลูกแบดตามชั่วโมงที่เล่นจริง'
  : 'คู่มือสำหรับจัดคู่แบดมินตัน ตั้งแต่ตั้งค่า สมาชิก จัดคู่ รอคิว แข่งอยู่ ประวัติ และแชร์ลิงก์'
)
</script>

<template>
  <section class="match-page match-page-help mx-auto grid max-w-5xl gap-4">
    <header class="match-page-heading">
      <div class="flex items-start gap-3">
        <span class="grid h-11 w-11 shrink-0 place-items-center rounded-md bg-court-500/10 text-court-700 dark:text-court-300">
          <BookOpen class="h-5 w-5" />
        </span>
        <div class="min-w-0">
          <p class="text-sm font-bold text-court-700 dark:text-court-300">{{ state.session.name }}</p>
          <h1 class="mt-1 text-2xl font-black leading-tight sm:text-3xl">{{ uiText(title) }}</h1>
          <p class="mt-2 text-sm font-semibold leading-6 text-stone-600 dark:text-stone-300">{{ uiText(subtitle) }}</p>
        </div>
      </div>
    </header>

    <div class="grid gap-3">
      <article
        v-for="(step, index) in steps"
        :key="step.title"
        class="rounded-lg border border-[#bdcec4] bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900"
      >
        <div class="flex items-start gap-3">
          <span class="grid h-10 w-10 shrink-0 place-items-center rounded-md bg-paper-100 text-court-700 dark:bg-stone-800 dark:text-court-300">
            <component :is="step.icon" class="h-5 w-5" />
          </span>
          <div class="min-w-0">
            <h2 class="text-lg font-black">{{ index + 1 }}. {{ step.title }}</h2>
            <p class="mt-1 text-sm font-medium text-court-700 dark:text-court-300">{{ step.description }}</p>
            <ol class="mt-3 grid list-decimal gap-2 pl-5 text-sm font-medium marker:font-bold marker:text-court-700 dark:marker:text-court-300 leading-6 text-stone-600 dark:text-stone-300">
              <li v-for="point in step.points" :key="point" class="pl-1">{{ point }}</li>
            </ol>
          </div>
        </div>
      </article>
    </div>
  </section>
</template>

<style scoped>
html:not(.dark) .match-page-help article { border-color:#bdcec4 !important }
</style>
