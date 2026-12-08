<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { X } from '@lucide/vue'
defineProps({ title: String, busy: Boolean })
const emit = defineEmits(['close'])
const dialog = ref(null)
onMounted(() => {
  dialog.value.showModal()
  dialog.value.focus({ preventScroll: true })
})
onBeforeUnmount(() => dialog.value.close())
</script>
<template>
  <dialog ref="dialog" :aria-label="title" @cancel.prevent="!busy && emit('close')">
    <div class="dialog-head">
      <h2>{{ title }}</h2>
      <button
        class="icon"
        type="button"
        aria-label="Закрыть"
        :disabled="busy"
        @click="emit('close')"
      >
        <X />
      </button>
    </div>
    <slot />
  </dialog>
</template>
