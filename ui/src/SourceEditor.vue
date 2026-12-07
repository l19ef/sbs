<script setup>
import { ref } from 'vue'
import { SlidersHorizontal, Link2 } from '@lucide/vue'
import Modal from './Modal.vue'
import Filters from './Filters.vue'
import { clone } from './config'
const props = defineProps({
  source: Object,
  client: Object,
  personal: Boolean,
  title: String,
  busy: Boolean,
  error: String,
})
const emit = defineEmits(['save', 'close'])
const draft = ref(clone(props.source))
const tab = ref('source')
function submit() {
  const sub = clone(draft.value)
  sub.url = sub.url?.trim()
  if (!sub.url || (!props.personal && !sub.tag?.trim())) {
    tab.value = 'source'
    return
  }
  if (sub.tag?.trim()) sub.tag = sub.tag.trim()
  else delete sub.tag
  for (const key of ['exclude', 'exclude_nodes', 'exclude_protocols', 'exclude_countries']) {
    if (sub[key]) sub[key] = sub[key].map((v) => v.trim()).filter(Boolean)
    if (!sub[key]?.length) delete sub[key]
  }
  emit('save', sub)
}
</script>
<template>
  <Modal :title="title" :busy="busy" @close="emit('close')">
    <form @submit.prevent="submit">
      <div class="tabs">
        <button type="button" :class="{ active: tab === 'source' }" @click="tab = 'source'">
          <Link2 />
          Источник
        </button>
        <button type="button" :class="{ active: tab === 'filters' }" @click="tab = 'filters'">
          <SlidersHorizontal />
          Исключения
        </button>
      </div>
      <div class="dialog-body">
        <template v-if="tab === 'source'">
          <label>
            {{ personal ? 'Название (необязательно)' : 'Название подписки' }}
            <input v-model="draft.tag" :required="!personal" placeholder="Например, Europe" autofocus />
          </label>
          <label>
            URL подписки
            <input type="url" required v-model.trim="draft.url" placeholder="https://" />
          </label>
          <div class="columns">
            <label>
              Формат
              <select v-model="draft.format">
                <option :value="undefined">Автоматически</option>
                <option value="auto" v-if="draft.format === 'auto'">auto</option>
                <option value="uri">URI</option>
                <option value="clash">Clash YAML</option>
              </select>
            </label>
            <label>
              Кодировка
              <select v-model="draft.encoding">
                <option :value="undefined">Автоматически</option>
                <option value="auto" v-if="draft.encoding === 'auto'">auto</option>
                <option value="plain">Обычный текст</option>
                <option value="base64">Base64</option>
              </select>
            </label>
          </div>
          <label class="check-line">
            <input type="checkbox" v-model="draft.emojify" />
            Добавлять флаги стран к названиям узлов
          </label>
        </template>
        <Filters v-else :source="draft" :client="client" />
        <p v-if="error" class="error" role="alert">{{ error }}</p>
      </div>
      <footer>
        <button type="button" :disabled="busy" @click="emit('close')">Отмена</button>
        <button class="primary" :disabled="busy">
          {{ personal ? 'Применить к клиенту' : 'Сохранить подписку' }}
        </button>
      </footer>
    </form>
  </Modal>
</template>
