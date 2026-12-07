<script setup>
import { computed, onBeforeUnmount, ref, watchEffect } from 'vue'
import { Moon, Sun } from '@lucide/vue'

const key = 'sbs.theme'
const system = window.matchMedia('(prefers-color-scheme: dark)')
const systemDark = ref(system.matches)
const preference = ref(null)
function readPreference() {
  try {
    const saved = localStorage.getItem(key)
    preference.value = ['light', 'dark'].includes(saved) ? saved : null
  } catch {
    // The switch also works for this session when storage is unavailable.
  }
}
readPreference()
const dark = computed(() => preference.value ? preference.value === 'dark' : systemDark.value)
const label = computed(() => dark.value ? 'Включить светлую тему' : 'Включить тёмную тему')

watchEffect(() => {
  const root = document.documentElement
  if (preference.value) root.dataset.theme = preference.value
  else delete root.dataset.theme
})
function toggle() {
  preference.value = dark.value ? 'light' : 'dark'
  try {
    localStorage.setItem(key, preference.value)
  } catch {
    // Keep using the selected theme in memory.
  }
}
function systemChanged(event) {
  systemDark.value = event.matches
}
function storageChanged(event) {
  if (event.key === key || event.key === null) readPreference()
}
system.addEventListener('change', systemChanged)
window.addEventListener('storage', storageChanged)
onBeforeUnmount(() => {
  system.removeEventListener('change', systemChanged)
  window.removeEventListener('storage', storageChanged)
})
</script>

<template>
  <button type="button" class="icon theme-toggle" :title="label" :aria-label="label" @click="toggle">
    <Sun v-if="dark" /><Moon v-else />
  </button>
</template>
