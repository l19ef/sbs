<script setup>
import { ref, shallowRef, computed, watch } from 'vue'
import { RefreshCw, Search, ChevronLeft, ChevronRight } from '@lucide/vue'
import { city, country, request } from './config'
const props = defineProps({ source: Object, client: Object })
const nodes = shallowRef([])
const loaded = ref(false),
  loading = ref(false),
  error = ref(''),
  query = ref(''),
  page = ref(0),
  refresh = ref(0)
const size = 40
watch(
  [
    () => props.source.url,
    () => props.source.format,
    () => props.source.encoding,
    () => props.source.tag,
    () => JSON.stringify(props.client),
    refresh,
  ],
  async (current, previous, cleanup) => {
    const controller = new AbortController()
    cleanup(() => controller.abort())
    nodes.value = []
    loaded.value = false
    error.value = ''
    page.value = 0
    if (!props.source.url || (previous?.length && current.at(-1) === previous.at(-1))) {
      loading.value = false
      return
    }
    loading.value = true
    try {
      const { url, format, encoding, tag } = props.source
      const response = await request('/api/preview', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url, format, encoding, tag, client: props.client }),
        signal: controller.signal,
      })
      const items = await response.json()
      if (!controller.signal.aborted) {
        nodes.value = items
        loaded.value = true
      }
    } catch (e) {
      if (!controller.signal.aborted) error.value = e.message
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  },
  { immediate: true },
)
const normalize = (key, value) => {
  value = value.trim()
  if (key === 'exclude_countries') return value.toUpperCase().replace(/^UK$/, 'GB')
  return value.toLowerCase()
}
const rules = computed(() =>
  Object.fromEntries(
    ['exclude_protocols', 'exclude_countries', 'exclude_cities', 'exclude_nodes'].map((key) => [
      key,
      new Set((props.source[key] || []).map((v) => normalize(key, v))),
    ]),
  ),
)
function toggle(key, value) {
  const items = props.source[key] || []
  if (rules.value[key].has(value)) props.source[key] = items.filter((v) => normalize(key, v) !== value)
  else props.source[key] = [...items, value]
}
const facets = computed(() =>
  [
    { title: 'Страны', field: 'country', key: 'exclude_countries', label: country },
    { title: 'Города США', field: 'city', key: 'exclude_cities', label: city },
    { title: 'Протоколы', field: 'protocol', key: 'exclude_protocols', label: (x) => x },
  ].map((group) => {
    const counts = new Map([...rules.value[group.key]].map((v) => [v, 0]))
    for (const n of nodes.value)
      if (n[group.field]) counts.set(n[group.field], (counts.get(n[group.field]) || 0) + 1)
    return {
      ...group,
      options: [...counts].sort(([a], [b]) => group.label(a).localeCompare(group.label(b), 'ru')),
    }
  }),
)
const allUS = computed(() => rules.value.exclude_countries.has('US'))
const patterns = computed(() => (props.source.exclude || []).map((s) => s.trim()).filter(Boolean))
function excluded(n) {
  return (
    rules.value.exclude_protocols.has(n.protocol) ||
    rules.value.exclude_countries.has(n.country) ||
    rules.value.exclude_cities.has(n.city) ||
    rules.value.exclude_nodes.has(n.id) ||
    patterns.value.some((p) => n.tag.includes(p))
  )
}
const excludedCount = computed(() => nodes.value.filter(excluded).length)
const matching = computed(() => {
  const q = query.value.trim().toLowerCase()
  return q
    ? nodes.value.filter((n) => [n.tag, n.protocol, n.server].some((s) => s.toLowerCase().includes(q)))
    : nodes.value
})
watch(query, () => {
  page.value = 0
})
const visible = computed(() => matching.value.slice(page.value * size, (page.value + 1) * size))
const missing = computed(() => {
  const found = new Set(nodes.value.map((n) => n.id))
  return [...rules.value.exclude_nodes].filter((id) => !found.has(id))
})
</script>
<template>
  <label>
    Исключить по части названия
    <textarea
      rows="2"
      placeholder="По одному фрагменту в строке"
      :value="(source.exclude || []).join('\n')"
      @input="source.exclude = $event.target.value.split('\n')"
    />
  </label>
  <div class="section-head">
    <h3>Узлы подписки</h3>
    <button type="button" class="quiet" :disabled="loading || !source.url" @click="refresh++">
      <RefreshCw />
      {{ loaded ? 'Обновить' : 'Загрузить узлы' }}
    </button>
  </div>
  <p v-if="loading" role="status">Загружаем узлы…</p>
  <p v-else-if="error" class="error" role="alert">{{ error }}</p>
  <p v-else-if="!source.url" class="hint">Укажите URL подписки, чтобы выбрать узлы.</p>
  <p v-if="loaded" class="summary" aria-live="polite">
    Останется
    <b>{{ nodes.length - excludedCount }}</b>
    из {{ nodes.length }} · Исключено {{ excludedCount }}
  </p>
  <p v-if="loaded" class="hint">Отметьте страны, города, протоколы или отдельные узлы, которые нужно исключить.</p>
  <div v-for="group in facets" :key="group.key">
    <template v-if="group.options.length">
      <h4>{{ group.title }}</h4>
      <div class="choices">
        <label v-for="[value, count] in group.options" :key="value" class="choice">
          <input
            type="checkbox"
            :disabled="group.field === 'city' && allUS"
            :checked="rules[group.key].has(value) || (group.field === 'city' && allUS)"
            @change="toggle(group.key, value)"
          />
          {{ group.label(value) }}
          <small>{{ count }}</small>
        </label>
      </div>
    </template>
  </div>
  <template v-if="loaded">
    <h4>Отдельные прокси</h4>
    <div class="search">
      <Search />
      <input v-model="query" aria-label="Найти прокси" placeholder="Название, сервер или протокол" />
    </div>
    <div class="node-list">
      <label v-for="n in visible" :key="n.id" class="node" :class="{ excluded: excluded(n) }">
        <input
          type="checkbox"
          :checked="rules.exclude_nodes.has(n.id)"
          @change="toggle('exclude_nodes', n.id)"
        />
        <span>
          <strong>{{ n.tag }}</strong>
          <small>{{ n.server }}:{{ n.port }} · {{ n.protocol }}</small>
        </span>
        <span class="node-status">{{ excluded(n) ? 'Исключён' : 'Включён' }}</span>
      </label>
      <p v-if="!visible.length" class="hint">Совпадений нет.</p>
    </div>
    <div v-if="matching.length > size" class="pager">
      <button class="icon" type="button" aria-label="Назад" :disabled="page === 0" @click="page--">
        <ChevronLeft />
      </button>
      {{ page + 1 }} / {{ Math.ceil(matching.length / size) }}
      <button
        class="icon"
        type="button"
        aria-label="Далее"
        :disabled="(page + 1) * size >= matching.length"
        @click="page++"
      >
        <ChevronRight />
      </button>
    </div>
  </template>
  <details v-if="missing.length && loaded">
    <summary>Сохранённые исключения вне списка · {{ missing.length }}</summary>
    <label v-for="id in missing" :key="id" class="choice">
      <input type="checkbox" checked @change="toggle('exclude_nodes', id)" />
      <code>{{ id }}</code>
    </label>
  </details>
</template>
