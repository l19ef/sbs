<script setup>
import { ref, computed } from 'vue'
import { Plus, Pencil, X } from '@lucide/vue'
import Modal from './Modal.vue'
import SourceEditor from './SourceEditor.vue'
import { clone, endpoint } from './config'
const props = defineProps({ client: Object, shared: Array, title: String, busy: Boolean, error: String })
const emit = defineEmits(['save', 'close'])
const draft = ref(clone(props.client)),
  inline = ref(null),
  search = ref('')
const entries = computed(() => draft.value.subscriptions || [])
const available = computed(() =>
  props.shared.filter((s) => s.tag.toLowerCase().includes(search.value.toLowerCase())),
)
const context = computed(() => {
  if (!inline.value) return undefined
  const tags = entries.value.map((s) => (typeof s === 'string' ? s : s.tag?.trim() || ''))
  tags[inline.value.index] = ''
  return { path: draft.value.path?.trim(), tags, index: inline.value.index }
})
function select(tag) {
  draft.value.subscriptions = entries.value.includes(tag)
    ? entries.value.filter((s) => s !== tag)
    : [...entries.value, tag]
}
function saveInline(sub) {
  const list = [...entries.value]
  list[inline.value.index] = sub
  draft.value.subscriptions = list
  inline.value = null
}
function submit() {
  const client = clone(draft.value)
  client.tag = client.tag.trim()
  client.path = client.path.trim()
  if (!client.token?.trim()) delete client.token
  emit('save', client)
}
</script>
<template>
  <Modal :title="title" :busy="busy" @close="emit('close')">
    <form @submit.prevent="submit">
      <div class="dialog-body">
        <label>
          Имя клиента
          <input v-model="draft.tag" required autofocus placeholder="Например, Алиса" />
        </label>
        <label>
          Файл шаблона
          <input v-model="draft.path" required placeholder="template.json" />
        </label>
        <label>
          Токен
          <input
            v-model="draft.token"
            type="password"
            autocomplete="new-password"
            placeholder="Сгенерировать автоматически"
          />
        </label>
        <h3>Общие подписки</h3>
        <p v-if="!shared.length" class="hint">
          Добавьте источник в разделе «Подписки», чтобы использовать его у нескольких клиентов.
        </p>
        <template v-else>
          <input
            v-if="shared.length > 6"
            v-model="search"
            aria-label="Поиск общей подписки"
            placeholder="Найти подписку"
          />
          <div class="choices">
            <label v-for="s in available" :key="s.tag" class="choice">
              <input
                type="checkbox"
                :checked="entries.includes(s.tag.trim())"
                @change="select(s.tag.trim())"
              />
              {{ s.tag }}
            </label>
          </div>
        </template>
        <div class="section-head">
          <h3>Персональные подписки</h3>
          <button type="button" class="quiet" @click="inline = { index: entries.length, source: {} }">
            <Plus />
            Добавить
          </button>
        </div>
        <p class="hint" v-if="entries.every((s) => typeof s === 'string')">
          Эти источники будут доступны только этому клиенту.
        </p>
        <template v-for="(s, i) in entries" :key="i">
          <div v-if="typeof s !== 'string'" class="inline-source">
            <span>{{ s.tag || endpoint(s.url) }}</span>
            <button
              type="button"
              class="icon"
              aria-label="Изменить источник"
              @click="inline = { index: i, source: s }"
            >
              <Pencil />
            </button>
            <button
              type="button"
              class="icon"
              aria-label="Убрать источник"
              @click="draft.subscriptions.splice(i, 1)"
            >
              <X />
            </button>
          </div>
        </template>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
      </div>
      <footer>
        <button type="button" :disabled="busy" @click="emit('close')">Отмена</button>
        <button class="primary" :disabled="busy">Сохранить клиента</button>
      </footer>
    </form>
  </Modal>
  <SourceEditor
    v-if="inline"
    personal
    :client="context"
    :source="inline.source"
    title="Персональная подписка"
    @close="inline = null"
    @save="saveInline"
  />
</template>
