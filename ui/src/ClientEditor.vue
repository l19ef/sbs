<script setup>
import { computed, nextTick, ref } from 'vue'
import { Plus, X } from '@lucide/vue'
import SourceEditor from './SourceEditor.vue'
import { endpoint, subscriptionName } from './config'
const props = defineProps({ client: Object, shared: Array, paths: Array })
defineEmits(['edit-template'])
const search = ref('')
const personalList = ref(null)
const entries = computed(() => props.client.subscriptions || [])
const available = computed(() =>
  props.shared.filter((s) => s.tag.toLowerCase().includes(search.value.toLowerCase())),
)
// Preserve each inline editor's local state when a sibling is removed.
const sourceKeys = new WeakMap()
let nextKey = 0
const personal = computed(() =>
  entries.value.flatMap((source, index) => {
    if (typeof source === 'string') return []
    if (!sourceKeys.has(source)) sourceKeys.set(source, ++nextKey)
    return [{ source, index, key: sourceKeys.get(source) }]
  }),
)
const tags = computed(() => entries.value.map((s) => (typeof s === 'string' ? s : s.tag?.trim() || '')))
function select(tag) {
  props.client.subscriptions = entries.value.includes(tag)
    ? entries.value.filter((s) => s !== tag)
    : [...entries.value, tag]
}
async function addPersonal() {
  props.client.subscriptions = [...entries.value, {}]
  await nextTick()
  personalList.value.querySelector('.personal-source:last-child input[type=url]')?.focus()
}
</script>
<template>
  <div class="client-columns">
    <section class="panel edit-section">
      <h2>Параметры клиента</h2>
      <div class="fields">
        <label>
          Имя клиента
          <input v-model="client.tag" autofocus required placeholder="Например, Алиса" />
        </label>
        <label>
          Файл шаблона
          <input v-model="client.path" list="known-template-files" required placeholder="template.json" />
        </label>
        <datalist id="known-template-files"><option v-for="p in paths" :key="p" :value="p" /></datalist>
        <button
          v-if="paths.includes(client.path?.trim())"
          type="button"
          class="quiet file-link"
          @click="$emit('edit-template', client.path.trim())"
        >
          Редактировать JSON шаблона
        </button>
        <label>
          Токен
          <input
            v-model="client.token"
            type="password"
            autocomplete="new-password"
            placeholder="Автоматический токен"
          />
        </label>
      </div>
    </section>
    <section class="panel edit-section">
      <h2>
        Общие подписки
        <span class="count">
          {{ entries.filter((s) => typeof s === 'string').length }} / {{ shared.length }}
        </span>
      </h2>
      <p v-if="!shared.length" class="hint">Общие источники можно добавить в разделе «Подписки».</p>
      <template v-else>
        <input
          v-if="shared.length > 6"
          v-model="search"
          aria-label="Поиск общей подписки"
          placeholder="Найти подписку"
        />
        <div class="assignment-list">
          <label v-for="s in available" :key="s.tag" class="assignment">
            <input type="checkbox" :checked="entries.includes(s.tag.trim())" @change="select(s.tag.trim())" />
            <span>
              {{ s.tag }}
              <small>{{ endpoint(s.url) }}</small>
            </span>
          </label>
          <p v-if="!available.length" class="hint">Совпадений нет.</p>
        </div>
      </template>
    </section>
  </div>
  <section class="panel edit-section">
    <div class="section-head">
      <h2>
        Персональные подписки
        <span class="count">{{ personal.length }}</span>
      </h2>
      <button type="button" @click="addPersonal">
        <Plus />
        Добавить
      </button>
    </div>
    <p v-if="!personal.length" class="hint">У клиента пока нет персональных источников.</p>
    <div ref="personalList">
      <article v-for="{ source, index, key } in personal" :key="key" class="personal-source">
        <div class="section-head">
          <h3>{{ subscriptionName(source) || 'Новая подписка' }}</h3>
          <button
            type="button"
            class="icon"
            aria-label="Убрать персональную подписку"
            title="Убрать из клиента"
            @click="client.subscriptions.splice(index, 1)"
          >
            <X />
          </button>
        </div>
        <SourceEditor personal :source="source" :client="{ path: client.path?.trim(), tags, index }" />
      </article>
    </div>
  </section>
</template>
