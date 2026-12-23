<script setup>
import { ArrowLeft, Moon, Sun, UserRound, X } from '@lucide/vue'
import { PhList as Menu } from '@phosphor-icons/vue'
import { ref, watch } from 'vue'

const props = defineProps({ auth: Object, title: String, currentView: String, theme: String, navigationLabel: String })
const emit = defineEmits(['back', 'toggle-theme'])
const menuOpen = ref(false)
watch(() => props.currentView, () => { menuOpen.value = false })
</script>

<template>
  <div class="workspace-stage">
    <section class="workspace">
      <aside class="workspace-sidebar">
        <div class="workspace-brand-row">
          <div class="workspace-brand">
            <img v-if="auth?.branding?.logoData" :src="auth.branding.logoData" alt="โลโก้ระบบ" class="workspace-logo" />
            <span v-else class="workspace-mark" aria-hidden="true"><i></i><i></i><i></i></span>
            <b>{{ auth?.branding?.systemName || 'LiveMatch' }}</b>
          </div>
          <div class="workspace-mobile-tools">
            <button class="workspace-icon" :aria-label="theme === 'dark' ? 'โหมดสว่าง' : 'โหมดมืด'" @click="emit('toggle-theme')"><Sun v-if="theme==='dark'" :size="18" /><Moon v-else :size="18" /></button>
            <button class="workspace-icon" :aria-label="menuOpen ? 'ปิดเมนู' : 'เปิดเมนู'" :aria-expanded="menuOpen" @click="menuOpen = !menuOpen"><X v-if="menuOpen" :size="20" /><Menu v-else :size="20" /></button>
          </div>
        </div>
        <nav class="workspace-navigation" :class="{ 'workspace-navigation-open': menuOpen }" :aria-label="navigationLabel || title">
          <p class="workspace-section-label">{{ title }}</p>
          <slot name="navigation" />
        </nav>
        <div class="workspace-side-controls" :class="{'workspace-side-controls-open':menuOpen}"><div class="workspace-nav-divider"></div><button class="workspace-nav workspace-back" @click="emit('back')"><ArrowLeft :size="17" />กลับ Admin dashboard</button></div>
        <div class="workspace-court-mark" aria-hidden="true"><div></div><span></span></div>
      </aside>
      <main class="workspace-main">
        <header class="workspace-topbar">
          <div class="workspace-crumb"><span>LiveMatch</span><span class="workspace-crumb-separator">/</span><span>{{ title }}</span></div>
          <div class="workspace-topbar-actions">
            <slot name="topbar" />
            <button class="workspace-icon workspace-desktop-theme" :aria-label="theme === 'dark' ? 'โหมดสว่าง' : 'โหมดมืด'" @click="emit('toggle-theme')"><Sun v-if="theme==='dark'" :size="18" /><Moon v-else :size="18" /></button>
            <div class="workspace-account"><span class="workspace-account-icon"><UserRound :size="17" /></span><span v-if="auth?.user?.name" class="workspace-account-name">{{ auth.user.name }}<small>ผู้ดูแลระบบ</small></span><span v-else class="workspace-account-name">ผู้ดูแลระบบ</span></div>
          </div>
        </header>
        <div class="workspace-content"><slot /></div>
      </main>
    </section>
  </div>
</template>

<style src="./adminWorkspace.css"></style>
