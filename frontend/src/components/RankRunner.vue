<script setup>
import { sprites, wolfTurn } from '../mascots'
defineProps({ tier: String })
</script>

<template>
  <div class="runner" :class="tier" aria-hidden="true">
    <div class="track">
      <div class="leap">
        <div class="animal" :style="{ backgroundImage: 'url('+sprites[tier]+')', '--turn': 'url('+wolfTurn+')' }"></div>
        <svg viewBox="0 0 32 28" class="bird">
          <path d="M2 5L24 12 22 20 2 25 6 18 1 14 6 11Z" fill="#fff" stroke="#c8eaff"/>
          <path d="M5 10L23 15M5 19L23 17" stroke="#859aa9"/>
          <path d="M21 11Q34 17 20 21Z" fill="#ffa92e"/>
        </svg>
      </div>
      <i v-for="n in 9" :key="n" :style="{ '--n':n }"></i>
    </div>
  </div>
</template>

<style scoped>
.runner{--light:#ffd473;position:absolute;inset:81% 0 5%;overflow:hidden;pointer-events:none;contain:layout paint;z-index:2;container-type:size}
.platinum{--light:#74daff}
.track{position:absolute;bottom:0;height:73%;aspect-ratio:3;animation:dash 4.3s linear .35s both}
.leap,.animal{position:absolute;inset:0}
.leap{animation:pounce 4.3s linear .35s both}
.vip .animal{--edge:inset(0 0 4%)}
.vip .track{height:92%}
.vip .leap{animation-name:royal}
.platinum .track{animation-name:curve}
.animal{background-size:200% 400%;background-repeat:no-repeat;animation:gallop .48s steps(1,end) .35s 9 both}
.bird{position:absolute;top:38%;left:93%;width:12%;animation:rally 4.3s linear .35s both}
i{position:absolute;bottom:3%;left:35%;height:14%;aspect-ratio:.5;background:var(--light);clip-path:polygon(50% 0,95% 60%,50% 100%,5% 60%);animation:dust .55s ease-out calc(.35s + var(--n)*.051s) 7 both}
@keyframes dust{
  from{opacity:0}
  15%{opacity:1}
  to{opacity:0;transform:translate(calc(-450% - var(--n)*105%),calc(-40% - var(--n)*38%)) rotate(145deg)}
}
@keyframes gallop{
  0%,100%{background-position:0 0}
  12.5%{background-position:100% 0}
  25%{background-position:0 33.333%}
  37.5%{background-position:100% 33.333%}
  50%{background-position:0 66.667%;clip-path:var(--edge,none)}
  62.5%{background-position:100% 66.667%;clip-path:var(--edge,none)}
  75%{background-position:0 100%;clip-path:none}
  87.5%{background-position:100% 100%}
}
@keyframes dash{
  from{transform:translateX(-150%)}
  to{transform:translateX(calc(100cqw + 100%))}
}
.has-mascot .vip .track{animation-name:cross}
@media (max-aspect-ratio:4/5){
  .has-mascot .vip .track{left:5%}
}
@keyframes cross{
  from{transform:translateX(-110%)}
  49%{transform:translateX(calc(49cqw - 50%))}
  53%{transform:translateX(calc(51cqw - 50%))}
  to{transform:translateX(100cqw)}
}
@keyframes pounce{
  0%,41%,68%,100%{transform:none}
  48%{transform:translateY(-23%) rotate(-5deg)}
  54%{transform:translateY(-35%)}
  61%{transform:translateY(-18%) rotate(5deg)}
}

/* Switch sheets for exactly the fifth stride, keeping the footfall clock. */
.platinum .animal{animation:gallop .48s steps(1,end) .35s 9 both,turn .48s steps(1,end) 2.27s}
@keyframes turn{from,to{background-image:var(--turn)}}
@keyframes royal{
  0%,41%,68%,100%{transform:none}
  54%{transform:translateY(-7%)}
}
@keyframes curve{
  0%{transform:translateX(-150%)}
  44%{transform:translateX(calc(47cqw - 50%));animation-timing-function:ease-in-out}
  56%{transform:translateX(calc(53cqw - 50%))}
  100%{transform:translateX(calc(100cqw + 100%))}
}
@keyframes rally{
  0%,28%{transform:translate(190%,-80%) rotate(20deg)}
  15%,40%{transform:translate(100%,75%) rotate(-20deg)}
  54%{transform:translate(-55%,80%)}
  65%,100%{transform:translate(520%,-50%) rotate(-35deg)}
}
@media(prefers-reduced-motion:reduce){.runner{display:none}}
</style>
