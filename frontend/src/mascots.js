export { default as wolfTurn } from './assets/turn-platinum.webp'
import vip from './assets/run-vip.webp'
import platinum from './assets/run-platinum.webp'

export const sprites = { vip, platinum }
export function mascotFor(players) {
  if (players.some(p => p.rank === 'vip')) return 'vip'
  return players.some(p => p.rank === 'platinum') ? 'platinum' : ''
}
