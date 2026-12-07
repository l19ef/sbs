<script setup>
import { ref, shallowRef, computed, watch } from 'vue'
import { RefreshCw, Search } from '@lucide/vue'
import FilterTree from './FilterTree.vue'
import { usCityLabel, country, protocolLabel, variantLabel, request } from './config'
const props = defineProps({ source: Object, client: Object })
const nodes = shallowRef([])
const loaded = ref(false),
  loading = ref(false),
  error = ref(''),
  query = ref(''),
  hideExcluded = ref(false),
  refresh = ref(0)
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
    ['exclude_protocols', 'exclude_countries', 'exclude_cities', 'exclude_servers', 'exclude_nodes'].map(
      (key) => [key, new Set((props.source[key] || []).map((v) => normalize(key, v)))],
    ),
  ),
)
function toggle(key, value) {
  const items = props.source[key] || []
  if (rules.value[key].has(value)) props.source[key] = items.filter((v) => normalize(key, v) !== value)
  else props.source[key] = [...items, value]
}
const locations = computed(() => {
  const countries = new Map([...rules.value.exclude_countries].map((id) => [id, 0]))
  const cities = new Map([...rules.value.exclude_cities].map((id) => [id, 0]))
  for (const n of nodes.value) {
    if (n.country) countries.set(n.country, (countries.get(n.country) || 0) + 1)
    if (n.city) cities.set(n.city, (cities.get(n.city) || 0) + 1)
  }
  if (cities.size && !countries.has('US')) countries.set('US', 0)
  return [...countries]
    .map(([id, count]) => ({
      id,
      count,
      label: country(id),
      cities:
        id === 'US'
          ? [...cities].map(([id, count]) => ({ id, count, label: usCityLabel(id) })).sort(byLabel)
          : [],
    }))
    .sort(byLabel)
})
function byLabel(a, b) {
  return a.label.localeCompare(b.label, 'ru', { numeric: true })
}
const protocols = computed(() => {
  const groups = new Map()
  function add(family, variant, count) {
    if (!groups.has(family))
      groups.set(family, { id: family, label: protocolLabel(family), count: 0, variants: new Map() })
    const group = groups.get(family)
    group.count += count
    if (variant) group.variants.set(variant, (group.variants.get(variant) || 0) + count)
  }
  for (const id of rules.value.exclude_protocols) add(id.split('/')[0], id.includes('/') ? id : '', 0)
  for (const n of nodes.value) add(n.protocol, n.variant, 1)
  return [...groups.values()].sort(byLabel).map(({ variants, ...group }) => ({
    ...group,
    children: [...variants].map(([id, count]) => ({ id, label: variantLabel(id), count })).sort(byLabel),
  }))
})
const patterns = computed(() => (props.source.exclude || []).map((s) => s.trim()).filter(Boolean))
function excludedByOtherRules(n) {
  return (
    rules.value.exclude_protocols.has(n.protocol) ||
    rules.value.exclude_protocols.has(n.variant) ||
    rules.value.exclude_countries.has(n.country) ||
    rules.value.exclude_cities.has(n.city) ||
    patterns.value.some((p) => n.tag.includes(p))
  )
}
const servers = computed(() => {
  const groups = new Map()
  for (const id of rules.value.exclude_servers) groups.set(id, [])
  for (const n of nodes.value) {
    if (!n.server_group) continue
    if (!groups.has(n.server_group)) groups.set(n.server_group, [])
    groups.get(n.server_group).push({
      id: n.id,
      label: n.tag,
      excludedByOtherRules: excludedByOtherRules(n),
      detail: protocolLabel(n.variant || n.protocol) + ' · ' + n.server + ':' + n.port,
    })
  }
  return [...groups]
    .map(([id, children]) => ({ id, label: id, count: children.length, children }))
    .sort(byLabel)
})
const excludedCount = computed(
  () =>
    nodes.value.filter(
      (n) =>
        excludedByOtherRules(n) ||
        rules.value.exclude_servers.has(n.server_group) ||
        rules.value.exclude_nodes.has(n.id),
    ).length,
)
const visibleServers = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q && !hideExcluded.value) return servers.value
  return servers.value.flatMap((group) => {
    const available = hideExcluded.value
      ? group.children.filter((c) => !c.excludedByOtherRules)
      : group.children
    const hidden = group.count - available.length
    if (hidden && !available.length) return []
    const matchesGroup = group.label.toLowerCase().includes(q)
    const visibleChildren = matchesGroup
      ? available
      : available.filter(
          ({ label, detail }) => label.toLowerCase().includes(q) || detail.toLowerCase().includes(q),
        )
    return matchesGroup || visibleChildren.length ? [{ ...group, hidden, visibleChildren }] : []
  })
})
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
  <p v-if="loaded" class="hint">
    Отметьте страны, города, серверы, протоколы или отдельные узлы, которые нужно исключить.
  </p>
  <section v-if="locations.length" aria-label="Страны">
    <h4>Страны</h4>
    <div class="choices">
      <template v-for="place in locations" :key="place.id">
        <label class="choice">
          <input
            type="checkbox"
            :checked="rules.exclude_countries.has(place.id)"
            :indeterminate="
              place.id === 'US' && !rules.exclude_countries.has('US') && rules.exclude_cities.size > 0
            "
            @change="toggle('exclude_countries', place.id)"
          />
          {{ place.label }} <small>{{ place.count }}</small>
        </label>
        <label v-for="item in place.cities" :key="item.id" class="choice">
          <input
            type="checkbox"
            :checked="rules.exclude_countries.has('US') || rules.exclude_cities.has(item.id)"
            :disabled="rules.exclude_countries.has('US')"
            @change="toggle('exclude_cities', item.id)"
          />
          {{ item.label }} <small>{{ item.count }}</small>
        </label>
      </template>
    </div>
  </section>
  <FilterTree
    v-if="protocols.length"
    title="Протоколы"
    :groups="protocols"
    :parents="rules.exclude_protocols"
    :leaves="rules.exclude_protocols"
    @parent="toggle('exclude_protocols', $event)"
    @leaf="toggle('exclude_protocols', $event)"
  />
  <FilterTree
    v-if="servers.length"
    title="Серверы"
    :groups="visibleServers"
    :parents="rules.exclude_servers"
    :leaves="rules.exclude_nodes"
    @parent="toggle('exclude_servers', $event)"
    @leaf="toggle('exclude_nodes', $event)"
  >
    <label v-if="loaded" class="check-line">
      <input v-model="hideExcluded" type="checkbox" />
      Скрыть узлы, исключённые другими фильтрами
    </label>
    <div v-if="loaded" class="search">
      <Search />
      <input v-model="query" aria-label="Найти прокси" placeholder="Название, сервер или протокол" />
    </div>
  </FilterTree>
  <details v-if="missing.length && loaded">
    <summary>Сохранённые исключения вне списка · {{ missing.length }}</summary>
    <label v-for="id in missing" :key="id" class="choice">
      <input type="checkbox" checked @change="toggle('exclude_nodes', id)" />
      <code>{{ id }}</code>
    </label>
  </details>
</template>
