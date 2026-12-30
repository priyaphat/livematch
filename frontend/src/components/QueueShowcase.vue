<script setup>
import { computed, ref, watch } from 'vue'
import RankRunner from './RankRunner.vue'
import { frames } from '../rankFrames'
import { t } from '../i18n'
import portraits from '../assets/queue-players.webp'
import arena from '../assets/queue-elements.jpg'

const props = defineProps({ mascot: String, rankEnabled: Boolean, motionUrl: String, match: { type: Object, required: true } })
const runner = ref('')
// Keep the entrance delay independent of layout and image loading.
watch(() => props.mascot, (tier, _, cleanup) => {
  runner.value = ''
  if (!tier || window.matchMedia?.('(prefers-reduced-motion: reduce)')?.matches) return
  const timer = setTimeout(() => { runner.value = tier }, 250)
  cleanup(() => clearTimeout(timer))
}, { immediate:true })
const clip = props.motionUrl
const playing = ref(false)
const broken = ref(new Set())
const sides = computed(() => ['A', 'B'].map(side => ({
  side, players: props.match.players.filter(p => p.side === side)
})))
const court = computed(() => {
  const raw = String(props.match.courtLabel || '').trim()
  if (!raw || raw === '-' || raw === 'รอเลือกสนาม') return t('รอเลือกสนาม', 'COURT TBA')
  const number = raw.replace(/^(?:สนาม|court)\s*/i, '').trim()
  return t('สนาม ', 'COURT ') + (number || raw)
})
</script>

<template>
  <section class="match-start-showcase" :class="{ ranked:rankEnabled, 'has-mascot':rankEnabled && mascot }" role="status" aria-live="assertive" data-testid="match-start-showcase"
    :style="{ '--arena': 'url(' + arena + ')' }">
    <video v-if="clip && motionUrl" :src="clip" aria-hidden="true" autoplay muted loop playsinline
      :class="{ playing }" @playing="playing = true" @error="playing = false" />
    <div class="shade" aria-hidden="true"></div>
    <header>
      <p>{{ t('เรียกลงสนาม', 'NOW CALLING') }} <b>/</b> {{ t('เกมที่', 'MATCH') }} {{ match.id }}</p>
      <h2>{{ court }}</h2>
    </header>
    <div class="match-showcase-lineup" :class="{ 'match-showcase-lineup--singles': match.isSingles }">
      <template v-for="{ side, players } in sides" :key="side">
        <div v-if="side === 'B'" class="impact" role="img" :aria-label="t('พบกัน', 'Versus')">
          <div class="burst" aria-hidden="true">
            <i v-for="n in 20" :key="n" :style="{ '--angle': n * 137.5 + 'deg', '--reach': (12 + n % 5 * 4) + 'vmin' }"></i>
          </div>
          <div class="metal"></div>
        </div>
        <div class="team" :class="'side-' + side">
          <article v-for="player in players" :key="player.slot" class="match-showcase-player">
            <div class="portrait" :class="player.rank && 'rank-'+player.rank">
              <div class="photo-window">
                <span v-if="!player.avatarUrl || broken.has(player.slot)" class="avatar" :class="player.slot"
                  :style="{ backgroundImage: 'url(' + portraits + ')' }"></span>
                <img v-else class="match-showcase-portrait-image" :src="player.avatarUrl" alt=""
                  data-local-fallback decoding="async" @error="broken.add(player.slot)" />
              </div>
              <span v-if="player.rank" class="rank-frame" :style="{ backgroundImage: 'url(' + frames[player.rank] + ')' }" :aria-label="player.rank"></span>
            </div>
            <div class="match-showcase-nameplate">
              <small v-if="!rankEnabled">{{ player.slot }}</small>
              <strong :class="{ long: player.name.length > 11, extra: player.name.length > 20 }">{{ player.name }}</strong>
            </div>
          </article>
          <div class="surge" aria-hidden="true"></div>
        </div>
      </template>
    </div>
    <RankRunner v-if="rankEnabled && runner" :tier="runner" />
    <footer>{{ t('กรุณาไปที่สนาม', 'PLEASE REPORT TO COURT') }}</footer>
  </section>
</template>

<style scoped>
.match-start-showcase {
  position: fixed; inset: 0; z-index: 80; overflow: hidden; isolation: isolate;
  background: #050813 var(--arena) center / 100% 100% no-repeat;
  color: #fff; text-align: center; font-weight: 900; line-height: 1.25;
  text-shadow: 0 .08em .18em #000, 0 0 .6em #030712;
  --line: linear-gradient(90deg, transparent, currentColor);
}
@media (max-width: 767px) { .match-start-showcase { display: none; } }
video, .shade { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; }
video { object-fit: fill; opacity: 0; }
video.playing { opacity: 1; }
.shade { background: linear-gradient(#04061370, transparent 24% 57%, #03051050 69%, #020410f2 85%, #02040cd9); }
header, footer { position: absolute; inset-inline: 0; z-index: 3; }
header { top: 4%; }
header p, footer, small { display: flex; align-items: center; justify-content: center; gap: .7em; }
header p, footer { font-size: clamp(16px, 2.55vmin, 42px); letter-spacing: .055em; }
header p::before, header p::after, footer::before, footer::after, small::before, small::after {
  content: ""; width: 4.5vw; height: .09em; background: var(--line); color: #ff8e34;
}
header p::after, footer::after, small::after { transform: scaleX(-1); color: #55dfff; }
header b { color: #ffbd67; }
header h2 { font-size: min(9.8vmin, 8vw); line-height: 1.4; overflow-wrap: anywhere; }
footer { bottom: 1%; }
.match-showcase-lineup {
  display: grid; grid-template-columns: 1fr 14% 1fr; align-items: center;
  position: absolute; inset: 19% 1% 12%;
}
.team { display: flex; position: relative; justify-content: center; height: 100%; min-width: 0; }
.side-A { --edge: #ffb154; --power: #ff3700; --from: -55%; }
.side-B { --edge: #89eaff; --power: #0479ff; --from: 55%; }
.match-showcase-player { width: 50%; position: relative; min-width: 0; }
.match-showcase-lineup--singles .match-showcase-player { width: 84%; }
.portrait {
  position: absolute; inset: auto -3% 16%; margin: auto; width: 106%;
  height: min(84%, 29vw); max-width: 51vh;
  mask-image: linear-gradient(#000 71%, transparent 99%);
}
.match-showcase-lineup--singles .portrait { height: min(88%, 48vw); max-width: 60vh; }
.portrait::after {
  content: ""; position: absolute; inset: 0;
  background: linear-gradient(12deg, var(--power), transparent 32%); opacity: .65;
  mask-image: linear-gradient(90deg, transparent, black 25% 75%, transparent);
}
.match-showcase-portrait-image, .avatar {
  position: absolute; inset: 0; width: 100%; height: 100%; display: block;
}
.match-showcase-portrait-image {
  object-fit: cover; object-position: center 32%;
  mask-image: radial-gradient(ellipse 51% 55% at 50% 51%, #000 60%, #000b 80%, transparent 100%);
}
.avatar {
  background-size: 200% 200%; width: 122%; left: -11%;
  mask-image: linear-gradient(90deg, transparent 10%, black 21% 79%, transparent 90%);
}
.A1 { background-position: left top; }
.A2 { background-position: right top; }
.B1 { background-position: left bottom; }
.B2 { background-position: right bottom; }
.match-showcase-nameplate {
  position: absolute; inset: 76% 2% auto; z-index: 2;
  display: grid; justify-items: center; gap: .4vmin;
}
small {
  color: var(--edge); font: italic 900 min(2.45vmin, 2vw)/1.3 Arial, sans-serif;
  letter-spacing: .08em; text-shadow: 0 0 .35em #000, 0 0 .6em var(--power);
}
small::before, small::after { color: var(--edge); height: 2px; width: 5vw; box-shadow: 0 .2em .7em var(--power); }
strong { font-size: min(5.4vmin, 3.35vw); line-height: 1.3; overflow-wrap: anywhere; max-width: 100%; }
strong.long { font-size: min(3.8vmin, 2.15vw); }
strong.extra { font-size: min(3vmin, 1.65vw); }
.impact { position: relative; margin: -3vh 9% 0; z-index: 1; }
.metal { position: relative; aspect-ratio: 342/238; background: url('../assets/queue-vs.svg') center / contain no-repeat; }
.metal::after {
  content: ""; position: absolute; inset: 16% 8% auto auto; width: 36%; height: 2.5%;
  background: linear-gradient(90deg, transparent, white 50%, transparent);
  transform: rotate(-7deg); box-shadow: 0 0 1vmin #6bdfff;
}
.surge, .burst { display: none; }

@media (max-aspect-ratio: 6/5) {
  .match-showcase-lineup { inset: 16% 1% 11%; }
  .match-showcase-lineup:not(.match-showcase-lineup--singles) .team { flex-direction: column; }
  .match-showcase-player { width: 100%; height: 50%; }
  .portrait { width: 100%; inset-inline: 0; height: 85%; max-width: 30vh; }
  .match-showcase-nameplate { top: 75%; }
  .match-showcase-lineup--singles .match-showcase-player { width: 100%; height: 100%; }
  .match-showcase-lineup--singles .portrait { bottom: 26%; }
  .match-showcase-lineup--singles .match-showcase-nameplate { top: 71%; }
  .impact { margin-inline: -4%; }
  strong { font-size: 4.1vw; }
  strong.long { font-size: 2.6vw; }
  strong.extra { font-size: 2.1vw; }
  .shade { background: linear-gradient(#03061563, transparent 25%, #020410ab 48%, transparent 63%, #020410db 87%); }
}
@media (prefers-reduced-motion: no-preference) {
  .portrait { animation: rush .51s cubic-bezier(.2,.76,.24,1) backwards; }
  .side-A article:first-child .portrait, .side-B article:nth-child(2) .portrait { animation-delay: .07s; }
  .surge {
    display: block; position: absolute; inset: -30% -19% -20%; opacity: 0;
    background: var(--arena) left bottom / 200% 100%;
    mask-image: linear-gradient(transparent 4%, black 46% 68%, transparent 85%);
    animation: collide .88s ease-out;
  }
  .side-B .surge { background-position: right bottom; }
  .metal { animation: slam .53s .25s cubic-bezier(.17,.75,.32,1) backwards; }
  .metal::after { animation: glint 2.6s .42s both infinite; }
  .burst { display: block; position: absolute; inset: 50% 0 auto; }
  .burst::before {
    content: ""; position: absolute; inset: -8vmin -90%; opacity: 0;
    background: radial-gradient(ellipse, white 8%, #c8f5ffce 20%, transparent 65%);
    animation: flash .46s .34s;
  }
  .burst i {
    position: absolute; left: 50%; width: 10vmin; height: .6vmin; opacity: 0;
    background: linear-gradient(35deg, #ff4800, #fffecb 80%);
    clip-path: polygon(0 50%, 77% 0, 100% 66%, 70% 100%);
    transform-origin: left; animation: scatter .72s .34s cubic-bezier(.1,.57,.37,1);
  }
  .burst i:nth-child(even) { height: 1.3vmin; background: linear-gradient(160deg, #005efe, #fff 60%, #00baff 65%); }
  .match-start-showcase.vs-exit-leave-active { transition: opacity .28s; }
  .vs-exit-leave-to { opacity: 0; }
  .vs-exit-leave-active .portrait { animation: recede .28s ease-in forwards; }
  .vs-exit-leave-active .surge { animation: dissipate .28s ease-out; }
  .vs-exit-leave-active .metal { animation: retreat .28s forwards; }
}
@keyframes rush {
  from { transform: translateX(var(--from)) scale(1.25); opacity: 0; }
  72% { transform: translateX(0) scale(.97); opacity: 1; }
}
@keyframes collide {
  from { transform: translateX(var(--from)) scale(1.75); opacity: .95; }
  43% { transform: translateX(0) scale(1.1); opacity: .72; }
  to { transform: translateY(-14%) scale(1.3); opacity: 0; }
}
@keyframes slam {
  from { transform: scale(3) rotate(-9deg); opacity: 0; }
  27% { transform: scale(.82); opacity: 1; }
  51% { transform: scale(1.08) rotate(2deg); }
}
@keyframes flash {
  from { opacity: 0; transform: scale(.16); }
  16% { opacity: 1; transform: scale(1); }
  to { opacity: 0; transform: scale(1.4,.04); }
}
@keyframes scatter {
  from { transform: rotate(var(--angle)) translateX(2vmin) scaleX(.1); opacity: 1; }
  34% { opacity: 1; }
  to { transform: rotate(var(--angle)) translateX(var(--reach)) scaleX(1.8); opacity: 0; }
}
@keyframes glint {
  0%, 45%, 100% { transform: translateX(20%) rotate(-7deg) scaleX(0); opacity: 0; }
  12% { transform: translateX(-18%) rotate(-7deg) scaleX(1.3); opacity: 1; }
}
@keyframes recede { to { transform: translateX(var(--from)) scale(.9); } }
@keyframes dissipate {
  from { opacity: .4; }
  to { opacity: 0; transform: translateX(var(--from)) scale(1.3); }
}
@keyframes retreat { to { transform: scale(.25) rotate(-6deg); } }
.portrait[class*="rank-"] {
  inset:auto 0 26%; width:min(84%,34vh); height:auto; aspect-ratio:2/3;
  margin:auto; mask-image:none;
  --opening:13.8% 9.6% 7.4%;
}
.portrait.rank-silver { --opening:15.3% 9.4% 9% }
.portrait.rank-gold { --opening:14% 9% 8.4% }
.portrait.rank-platinum { --opening:16.4% 11% 9.4% }
.portrait.rank-vip { --opening:20% 11% 13.9% }
.match-showcase-lineup--singles .portrait[class*="rank-"] { bottom:30%; width:min(88%,32vh) }
@media (max-aspect-ratio:6/5) {
  .match-showcase-lineup:not(.match-showcase-lineup--singles) .portrait[class*="rank-"] {width:min(80%,17vh)}
  .match-showcase-lineup--singles .portrait[class*="rank-"] { width:min(78%,31vh) }
}
.portrait[class*="rank-"] :is(.avatar,.match-showcase-portrait-image) { mask-image:none }
.portrait[class*="rank-"] .match-showcase-portrait-image {
  width:100%;height:100%;inset:0;object-fit:cover;
}
.portrait[class*="rank-"] .photo-window {position:absolute;inset:var(--opening);overflow:hidden}
.portrait[class*="rank-"] .photo-window .avatar {
  inset:0 auto 0 50%;transform:translateX(-50%);width:auto;height:100%;aspect-ratio:1;
}
.portrait[class*="rank-"]::after{display:none}
.rank-frame {position:absolute;inset:0;pointer-events:none;background:center/contain no-repeat}
.rank-frame::after { content:'';position:absolute;top:9%;left:47.5%;width:5%;aspect-ratio:1;background:#fff;clip-path:polygon(50% 0,58% 42%,100% 50%,58% 58%,50% 100%,42% 58%,0 50%,42% 42%);animation:rank-glint 3s ease-in-out infinite }
.rank-gold .rank-frame::after,.rank-platinum .rank-frame::after {width:10%;left:45%;top:6%}
@keyframes rank-glint {0%,40%,100%{opacity:0;transform:scale(.4)}55%{opacity:1;transform:scale(1.6) rotate(45deg)}}
@media(prefers-reduced-motion:reduce){.rank-frame::after{animation:none}}

.ranked header{top:1%}
.ranked header h2{font-size:min(8vmin,7vw);line-height:1.18}
/* Overlay the lower frame edges. Names and the court prompt stay in front. */
.ranked .runner{position:absolute;inset:auto 0 1%;height:30%;z-index:2;pointer-events:none}
.ranked .match-showcase-nameplate,.ranked footer{z-index:3;text-shadow:0 .06em .12em #000,0 0 .35em #000,0 0 .6em #030712}
.ranked .impact{z-index:3}
@media(min-aspect-ratio: 1201/1000){
  .ranked .match-showcase-lineup{inset:13% 1% 6%;grid-template-columns:1fr 12% 1fr}
  .ranked .team{gap:min(1vw,24px)}
  .ranked .match-showcase-player{width:min(48.5%,37.6vh)}
  .ranked .match-showcase-lineup--singles .match-showcase-player{width:70%}
  .ranked .portrait[class*="rank-"]{width:min(100%,37.6vh);bottom:30%}
  .ranked .match-showcase-nameplate{top:71%}
  .ranked .impact{margin-top:-12vh}
  .ranked .portrait:not([class*="rank-"]){bottom:30%;height:min(70%,26vw)}
}
@media(max-aspect-ratio:6/5){
  .ranked .match-showcase-lineup{inset:13% 1% 16%}
  .ranked .match-showcase-lineup:not(.match-showcase-lineup--singles) .portrait[class*="rank-"]{width:min(78%,17.3vh)}
  .ranked .match-showcase-lineup--singles .portrait[class*="rank-"]{width:min(86%,33vh)}
  .ranked strong{font-size:min(3.8vw,3.8vh)}
  .ranked strong.long{font-size:min(2.4vw,2.6vh)}
  .ranked strong.extra{font-size:min(1.95vw,2vh)}
}
</style>
