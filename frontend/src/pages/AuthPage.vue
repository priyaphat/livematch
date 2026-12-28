<script setup>
import { uiText, t } from '../i18n'
import { ref } from 'vue'
import { Check, KeyRound, Mail, MessageCircleWarning, Moon, ShieldCheck, Sparkles, Sun, Trophy, UserPlus, Zap } from '@lucide/vue'
import SupportIssueModal from '../components/SupportIssueModal.vue'


const props = defineProps([
  'forms',
  'auth',
  'loginAdmin',
  'registerAdmin',
  'forgotPassword',
  'resetPassword',
  'language',
  'toggleLanguage',
  'toggleTheme',
  'state',
  'submitSupportIssue'
])

const showSupportIssue = ref(false)


const highlights = [
  'สุ่มคู่แบดแบบบาลานซ์ตามระดับมือและจำนวนเกม',
  'จัดคิว เริ่มเกม จบเกม และบันทึกประวัติในที่เดียว',
  'คิดค่าใช้จ่ายรายคนจากค่าสนาม ลูกแบด และค่า session',
  'มีหน้าแชร์ QR ให้สมาชิกดูคิวและค่าใช้จ่ายเอง'
]
</script>

<template>
  <section class="match-login match-login-v2 mx-auto grid max-w-5xl lg:grid-cols-[1.05fr_0.95fr] lg:items-stretch">
    <aside class="match-login-intro">
      <div class="match-login-brand">
        <span class="match-brand-mark"><i></i><i></i><i></i></span>
        <span><b>LiveMatch</b><small>{{ uiText('ระบบจัดก๊วนแบดมินตัน') }}</small></span>
      </div>
      <div class="match-login-court" aria-hidden="true"><div class="match-login-court-diagram"><i></i><i></i><i></i><b></b></div><span></span></div>
      <div class="match-login-copy">
        <h1>{{ uiText('จัดการสนาม') }}<br>{{ uiText('และก๊วนแบดมินตัน') }}</h1>
        <p>{{ uiText('รับสมาชิก สุ่มคู่ จัดคิว และสรุปค่าใช้จ่ายในที่เดียว') }}</p>
        <ul class="match-login-features">
          <li v-for="item in highlights" :key="item"><Check :size="16" /> {{ uiText(item) }}</li>
        </ul>
        <div class="match-login-offer"><span>{{ uiText('ช่วงเปิดโปรแกรม') }}</span><b>49 coin</b><del>59 coin</del></div>
      </div>
    </aside>

    <div class="match-login-form rounded-lg border border-stone-200 bg-white p-5 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:p-6">
      <div class="flex items-start justify-between gap-4">
        <div>
          <p class="text-xs font-semibold text-court-700 dark:text-court-300">{{ uiText('สำหรับผู้ดูแลสนาม') }}</p>
          <h2 class="match-login-heading mt-2 text-2xl font-black">{{ forms.authMode === 'reset' ? uiText('ตั้งรหัสผ่านใหม่') : forms.authMode === 'forgot' ? uiText('รีเซ็ตรหัสผ่าน') : uiText('เข้าสู่ระบบ') }}</h2>
          <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('เข้าสู่ระบบด้วยบัญชีแอดมินที่ได้รับจากผู้ดูแลระบบ') }}</p>
        </div>
        <div class="flex shrink-0 items-center gap-2">
          <button
            class="hidden"
            :title="language === 'th' ? 'Switch to English' : 'เปลี่ยนเป็นภาษาไทย'"
            @click="toggleLanguage"
          >
            {{ language === 'th' ? 'EN' : 'TH' }}
          </button>
          <button
            class="hidden"
            :title="state.theme === 'dark' ? 'Light mode' : 'Dark mode'"
            @click="toggleTheme"
          >
            <Sun v-if="state.theme === 'dark'" class="h-5 w-5" />
            <Moon v-else class="h-5 w-5" />
          </button>
          <span class="grid h-11 w-11 place-items-center rounded-md bg-court-500 text-white">
            <ShieldCheck class="h-6 w-6" />
          </span>
        </div>
      </div>

      <div class="match-login-preferences mt-4 flex flex-wrap gap-2">
        <button
          class="inline-flex h-9 items-center justify-center gap-2 rounded-md border border-stone-200 bg-white px-3 text-xs font-semibold text-stone-700 transition hover:bg-paper-50 dark:bg-stone-900 dark:text-stone-100 dark:hover:bg-stone-950"
          :title="language === 'th' ? 'Switch to English' : 'เปลี่ยนเป็นภาษาไทย'"
          @click="toggleLanguage"
        >
          <span>{{ t('ภาษา', 'Language') }}</span>
          <span>{{ language === 'th' ? 'EN' : 'TH' }}</span>
        </button>
        <button
          class="inline-flex h-9 items-center justify-center gap-2 rounded-md border border-stone-200 bg-white px-3 text-xs font-semibold text-stone-700 transition hover:bg-paper-50 dark:bg-stone-900 dark:text-stone-100 dark:hover:bg-stone-950"
          :title="state.theme === 'dark' ? 'Light mode' : 'Dark mode'"
          @click="toggleTheme"
        >
          <Sun v-if="state.theme === 'dark'" class="h-5 w-5" />
          <Moon v-else class="h-5 w-5" />
          <span>{{ state.theme === 'dark' ? 'Light' : 'Dark' }}</span>
        </button>
      </div>

      <div class="mt-5 grid gap-3">
        <label v-if="forms.authMode !== 'reset'" class="grid gap-2 text-sm font-bold">
          {{ uiText('อีเมล') }}
          <input v-model="forms.authEmail" type="email" autocomplete="username" class="h-12 rounded-md border border-stone-200 bg-paper-50 px-4 outline-none transition focus:border-court-500 focus:ring-4 focus:ring-court-500/10 dark:border-stone-700 dark:bg-stone-800" placeholder="admin@example.com" />
        </label>

        <label v-if="forms.authMode !== 'forgot'" class="grid gap-2 text-sm font-bold">
          {{ uiText('รหัสผ่าน') }}
          <input v-model="forms.authPassword" type="password" :autocomplete="forms.authMode === 'reset' ? 'new-password' : 'current-password'" class="h-12 rounded-md border border-stone-200 bg-paper-50 px-4 outline-none transition focus:border-court-500 focus:ring-4 focus:ring-court-500/10 dark:border-stone-700 dark:bg-stone-800" :placeholder="uiText('อย่างน้อย 8 ตัวอักษร')" @keyup.enter="forms.authMode === 'reset' ? resetPassword() : loginAdmin()" />
        </label>

        <p v-if="forms.authMessage" class="rounded-md bg-court-500/10 px-3 py-2 text-sm font-bold text-court-700 dark:text-court-300">{{ uiText(forms.authMessage) }}</p>
        <p v-if="forms.authError" class="rounded-md bg-red-50 px-3 py-2 text-sm font-bold text-red-700 dark:bg-red-950/40 dark:text-red-200">{{ uiText(forms.authError) }}</p>

        <button v-if="forms.authMode === 'login'" class="match-login-submit inline-flex h-12 items-center justify-center gap-2 rounded-md bg-court-600 px-5 font-bold text-white transition hover:bg-court-700 disabled:opacity-60" :disabled="auth.loading" @click="loginAdmin">
          <KeyRound class="h-5 w-5" />
          {{ auth.loading ? uiText('กำลังเข้าสู่ระบบ') : uiText('เข้าสู่ระบบ') }}
        </button>
        <button v-else-if="forms.authMode === 'forgot'" class="inline-flex h-12 items-center justify-center gap-2 rounded-md bg-shuttle-500 px-5 font-bold text-stone-950 transition hover:bg-shuttle-400 disabled:opacity-60" :disabled="auth.loading" @click="forgotPassword">
          <Mail class="h-5 w-5" />
          {{ auth.loading ? uiText('กำลังส่งอีเมล') : uiText('ส่งอีเมลรีเซ็ตรหัสผ่าน') }}
        </button>
        <button v-else class="inline-flex h-12 items-center justify-center gap-2 rounded-md bg-court-500 px-5 font-bold text-white transition hover:bg-court-600 disabled:opacity-60" :disabled="auth.loading" @click="resetPassword">
          <KeyRound class="h-5 w-5" />
          {{ auth.loading ? uiText('กำลังรีเซ็ต') : uiText('ตั้งรหัสผ่านใหม่') }}
        </button>
      </div>

      <div class="mt-5 border-t border-stone-200 pt-4 dark:border-stone-700">
        <button class="inline-flex h-11 w-full items-center justify-center gap-2 rounded-md border border-stone-200 bg-paper-50 px-4 text-sm font-black dark:border-stone-700 dark:bg-stone-800" @click="showSupportIssue = true">
          <MessageCircleWarning class="h-5 w-5 text-court-600 dark:text-court-300" />
          {{ uiText('ติดต่อแอดมิน / แจ้งปัญหา') }}
        </button>
      </div>
    </div>
    <footer class="py-3 text-center text-xs font-semibold text-stone-500 dark:text-stone-400 lg:col-span-2">
      Copyright 2026 LiveMatch v2.1 · Contact
      <a class="font-black text-court-700 underline-offset-4 hover:underline dark:text-court-300" href="https://www.vibestudio.work/" target="_blank" rel="noopener noreferrer">vibestudio.work</a>
    </footer>
    <SupportIssueModal v-if="showSupportIssue" :submit-support-issue="props.submitSupportIssue" @close="showSupportIssue = false" />
  </section>
</template>
