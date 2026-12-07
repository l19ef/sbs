<script setup>
defineProps({ busy: Boolean, dirty: Boolean, error: String, cancelDisabled: Boolean, saveDisabled: Boolean })
defineEmits(['cancel'])
</script>
<template>
  <div class="save-bar">
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <div class="save-line">
      <span class="draft-state" aria-live="polite">{{ dirty ? 'Есть несохранённые изменения' : '' }}</span>
      <button type="button" :disabled="busy || cancelDisabled" @click="$emit('cancel')">Отмена</button>
      <button type="submit" class="primary" :disabled="busy || saveDisabled">
        <template v-if="busy">Сохранение…</template>
        <slot v-else />
      </button>
    </div>
  </div>
</template>
