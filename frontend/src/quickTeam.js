import { t } from './i18n'

export const quickTeamSlots = ['a1', 'a2', 'b1', 'b2']

function playerNumber(value) {
  const raw = String(value ?? '').trim()
  return /^\d+$/.test(raw) && Number.isSafeInteger(Number(raw)) && Number(raw) > 0 ? Number(raw) : null
}

function issue(slot, message) {
  return { slot, message }
}

export function quickTeamPlayer(state, value) {
  const id = playerNumber(value)
  return id === null ? null : (state.players || []).find(player => Number(player.id) === id) || null
}

export function validateQuickTeamSlot(state, values, slot) {
  const value = String(values[slot] ?? '').trim()
  if (!value) return issue(slot, t('กรุณากรอกเลขผู้เล่น', 'Enter a player number.'))
  const id = playerNumber(value)
  if (id === null) return issue(slot, t('เลขผู้เล่นต้องเป็นจำนวนเต็มมากกว่า 0', 'Enter a positive whole player number.'))
  const player = quickTeamPlayer(state, value)
  if (!player) return issue(slot, t('ไม่พบผู้เล่นเลข #', 'Player number #') + id + t(' ใน Session นี้', ' was not found in this session.'))
  const name = player.name || '#' + id
  if (!player.active) return issue(slot, name + t(' ไม่ได้อยู่ในรายชื่อผู้เล่นที่ใช้งาน', ' is not an active player.'))
  if (player.paid) return issue(slot, name + t(' ชำระเงินแล้ว กรุณาเปิดให้กลับมาเล่นก่อน', ' has paid. Reopen them for play first.'))
  if (quickTeamSlots.some(other => other !== slot && playerNumber(values[other]) === id)) {
    return issue(slot, name + t(' ถูกเลือกซ้ำในทีมนี้', ' is already selected in this match.'))
  }
  if (!player.libero) {
    const hasPlayer = match => quickTeamSlots.some(key => Number(match[key]) === id)
    if ((state.live || []).some(hasPlayer)) return issue(slot, name + t(' กำลังแข่งขันอยู่', ' is currently playing.'))
    if ((state.queue || []).some(hasPlayer)) return issue(slot, name + t(' อยู่ในคิวรอลงสนาม', ' is already in the court queue.'))
    if ((state.pending || []).some(hasPlayer)) return issue(slot, name + t(' อยู่ในทีมรอยืนยัน', ' is already in a pending match.'))
  }
  return null
}

export function validateQuickTeam(state, values, level) {
  for (const slot of quickTeamSlots) {
    const error = validateQuickTeamSlot(state, values, slot)
    if (error) return { error }
  }
  const match = Object.fromEntries(quickTeamSlots.map(slot => [slot, playerNumber(values[slot])]))
  const selectedSlots = new Map(quickTeamSlots.map(slot => [match[slot], slot]))
  for (const couple of state.couples || []) {
    const a = selectedSlots.get(Number(couple.a))
    const b = selectedSlots.get(Number(couple.b))
    if (Boolean(a) !== Boolean(b)) return { error: issue(a || b, t('ผู้เล่นที่กำหนดเป็นคู่ต้องเลือกมาด้วยกัน', 'Both players of a fixed pair must be selected.')) }
    if (a && a[0] !== b[0]) return { error: issue(b, t('ผู้เล่นที่กำหนดเป็นคู่ต้องอยู่ทีมเดียวกัน', 'Fixed pairs must be on the same team.')) }
  }
  if (!level || !(state.settings?.levels || []).includes(level)) return { error: issue('level', t('ไม่พบระดับมือเริ่มต้น กรุณาตรวจสอบระดับมือในเมนูตั้งค่า Session', 'No valid default skill level. Check the session settings.')) }
  return { match: { ...match, level } }
}

export function quickTeamErrorMessage(error) {
  const code = String(error?.code || '').toUpperCase()
  const message = String(error?.message || '')
  if (code === 'SESSION_READ_ONLY' || code === 'SESSION_EXPIRED') return t('Session นี้เปิดดูย้อนหลังได้เท่านั้น กรุณาสร้าง Session ใหม่', 'This session is read-only. Create a new session.')
  if (error?.status === 401 || code === 'SESSION_REVOKED' || code === 'SESSION_TOKEN_STALE') return t('เซสชันเข้าสู่ระบบหมดอายุ กรุณาเข้าสู่ระบบใหม่', 'Your sign-in has expired. Sign in again.')
  if (code === 'SESSION_VERSION_CONFLICT' || error?.status === 409) return t('ข้อมูล Session เปลี่ยนแปลง กรุณาตรวจรายชื่อแล้วลองใหม่', 'Session data has changed. Review the players and try again.')
  if (error?.status === 403) return t('ไม่มีสิทธิ์สร้างทีมใน Session นี้', 'You do not have permission to create a team in this session.')
  if (error?.status === 429) return t('มีการเรียกใช้งานถี่เกินไป กรุณารอสักครู่แล้วลองใหม่', 'Too many requests. Please wait and try again.')
  const known = {
    'กรุณาเลือกผู้เล่น A1 และ B1': () => t('กรุณาเลือกผู้เล่นให้ครบทั้ง 4 คน', 'Select all four players.'),
    'จัดทีมได้เฉพาะ 1 ต่อ 1 หรือ 2 ต่อ 2 เท่านั้น': () => t('กรุณาเลือกผู้เล่นให้ครบทั้ง 4 คน', 'Select all four players.'),
    'ผู้เล่นในทีมต้องไม่ซ้ำกัน': () => t('ผู้เล่นในทีมต้องไม่ซ้ำกัน', 'Players must be unique.'),
    'มีผู้เล่นที่ไม่ว่างหรือไม่สามารถจัดทีมได้': () => t('มีผู้เล่นที่ไม่ว่างหรือไม่สามารถจัดทีมได้ กรุณาตรวจรายชื่ออีกครั้ง', 'A player is unavailable. Review the selection.'),
    'คู่ที่กำหนดไว้ต้องถูกเลือกมาด้วยกัน': () => t('ผู้เล่นที่กำหนดเป็นคู่ต้องเลือกมาด้วยกัน', 'Both players of a fixed pair must be selected.'),
    'คู่ที่กำหนดไว้ต้องอยู่ทีมเดียวกัน': () => t('ผู้เล่นที่กำหนดเป็นคู่ต้องอยู่ทีมเดียวกัน', 'Fixed pairs must be on the same team.'),
    'กรุณาเลือกระดับมือที่ถูกต้อง': () => t('ไม่พบระดับมือเริ่มต้น กรุณาตรวจสอบระดับมือในเมนูตั้งค่า Session', 'No valid default skill level. Check the session settings.')
  }
  if (Object.hasOwn(known, message)) return known[message]()
  if (!error?.status && error instanceof TypeError) return t('การเชื่อมต่อขัดข้อง กรุณาตรวจรายการรอยืนยันก่อนลองอีกครั้ง', 'Connection failed. Check pending matches before retrying.')
  return t('สร้างทีมไม่สำเร็จ กรุณาตรวจรายการรอยืนยันแล้วลองอีกครั้ง', 'Could not create the team. Check pending matches and try again.')
}
