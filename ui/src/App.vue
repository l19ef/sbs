<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Layers3,
  UsersRound,
  Radio,
  Settings2,
  ChevronRight,
  Search,
  Plus,
  Copy,
  Pencil,
  Trash2,
  FileJson2,
  Check,
  PanelLeft,
  Link2,
  Folder,
} from '@lucide/vue'
import ThemeToggle from './ThemeToggle.vue'
import ClientEditor from './ClientEditor.vue'
import SourceEditor from './SourceEditor.vue'
import Modal from './Modal.vue'
import EditorActions from './EditorActions.vue'
import TemplateList from './TemplateList.vue'
import TemplateEditor from './TemplateEditor.vue'
import { changes, cleanSource, clone, endpoint, filterLabels, request, subscriptionName } from './config'
const sections = [
  { key: 'clients', name: 'Клиенты', icon: UsersRound, description: 'Профили, ссылки и персональные подписки' },
  { key: 'sources', name: 'Подписки', icon: Radio, description: 'Общие источники прокси и правила исключений' },
  { key: 'files', name: 'Шаблоны', icon: FileJson2, description: 'JSON-файлы для генерации конфигураций' },
  { key: 'settings', name: 'Сервер', icon: Settings2, description: 'Порт выдачи конфигов и TLS-сертификаты' },
]
const router = useRouter()
const route = useRoute()
const section = computed(() => route.name)
const config = ref(null),
  revision = ref(''),
  query = ref(''),
  editor = ref(null),
  busy = ref(false),
  error = ref(''),
  loadError = ref(''),
  message = ref(''),
  nav = ref(false)
const files = ref([])
const filesError = ref('')
const templatePaths = computed(() => [
  ...new Set(
    [...(config.value?.template_files || []), ...clients.value.map((c) => c.path)].map((path) => path.trim()),
  ),
])
async function refreshFiles() {
  try {
    files.value = await (await request('/api/templates')).json()
    filesError.value = ''
  } catch (e) {
    filesError.value = e.message
  }
}
const clients = computed(() => config.value?.templates || [])
const sources = computed(() => config.value?.subscriptions || [])
const current = computed(() => sections.find((item) => item.key === section.value))
const onClients = computed(() => section.value === 'clients')
const assignedClients = computed(() => {
  const groups = new Map()
  clients.value.forEach((client, index) => {
    for (const tag of client.subscriptions || []) {
      if (typeof tag !== 'string') continue
      if (!groups.has(tag)) groups.set(tag, [])
      groups.get(tag).push({ name: client.tag, index })
    }
  })
  return groups
})
const sourceIndex = computed(() => new Map(sources.value.map((source, index) => [source.tag.trim(), index])))
const isEditing = computed(() =>
  ['client', 'source', 'settings', 'file', 'registerFile'].includes(editor.value?.kind),
)
const dirty = computed(() => isEditing.value && JSON.stringify(editor.value.draft) !== editor.value.initial)
const hasPendingChanges = computed(
  () =>
    dirty.value ||
    (editor.value?.returnTo && JSON.stringify(editor.value.returnTo.draft) !== editor.value.returnTo.initial),
)
const editingSettings = computed(() => editor.value?.kind === 'settings')
const editingDialog = computed(() => isEditing.value && !editingSettings.value)
const heading = ref(null)
function focusHeading() {
  nextTick(() => {
    heading.value?.focus({ preventScroll: true })
    window.scrollTo(0, 0)
  })
}
function warnOnUnload(event) {
  if (hasPendingChanges.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}
onMounted(() => window.addEventListener('beforeunload', warnOnUnload))
onBeforeUnmount(() => window.removeEventListener('beforeunload', warnOnUnload))
const rows = computed(() =>
  (onClients.value ? clients.value : sources.value)
    .map((item, i) => ({
      item,
      i,
      users: assignedClients.value.get(item.tag.trim()) || [],
      filters: onClients.value ? [] : filterLabels(item),
    }))
    .filter(({ item }) => {
      const parts = onClients.value
        ? [item.tag, item.path, ...(item.subscriptions || []).map((s) => subscriptionName(s, false))]
        : [item.tag, endpoint(item.url)]
      return parts.join(' ').toLowerCase().includes(query.value.toLowerCase().trim())
    }),
)
const settingsKeys = ['port', 'tls_cert', 'tls_key']
const settingsLabels = {
  port: 'Порт выдачи конфигов',
  tls_cert: 'TLS-сертификат',
  tls_key: 'Закрытый ключ TLS',
}
// Older configs can use the same tag for clients with distinct explicit tokens.
const clientsByTag = computed(() => {
  const groups = new Map()
  clients.value.forEach((client, index) => {
    const tag = client.tag.trim()
    if (!groups.has(tag)) groups.set(tag, [])
    groups.get(tag).push(index)
  })
  return groups
})
function itemLink(kind, index = -1, copy = false) {
  if (index < 0) return { name: section.value, query: { new: kind } }
  const list = kind === 'client' ? clients.value : sources.value
  const tag = list[index].tag.trim()
  const key = copy ? 'copy' : kind
  const params = { [key]: tag }
  const matches = kind === 'client' ? clientsByTag.value.get(tag) : undefined
  if (matches?.length > 1) params.occurrence = matches.indexOf(index) + 1
  return { name: section.value, query: params }
}
function fileLink(path, fromClient = false) {
  return { name: section.value, query: { ...(fromClient ? route.query : {}), file: path } }
}
function parentLocation(location) {
  const { file, ...query } = location.query
  return router.resolve({ name: location.name, query: file !== undefined ? query : {} })
}

let acceptedDestination
const removeGuard = router.beforeEach((to, from) => {
  if (acceptedDestination === to.fullPath) {
    acceptedDestination = undefined
    return true
  }
  if (busy.value) return false
  if (to.query.file && editor.value?.kind === 'client' && parentLocation(to).fullPath === from.fullPath)
    return true
  const returningToParent = editor.value?.returnTo && parentLocation(from).fullPath === to.fullPath
  return (
    !(returningToParent ? dirty.value : hasPendingChanges.value) ||
    window.confirm('Выйти без сохранения изменений?')
  )
})
onBeforeUnmount(removeGuard)

function restorePage() {
  nav.value = false
  error.value = ''
  if (!config.value) return
  if (section.value === 'home') {
    editor.value = null
    focusHeading()
    return
  }
  const params = route.query
  const parentPath = parentLocation(route).fullPath
  const previous = editor.value
  const key = ['client', 'source', 'copy'].find((name) => Object.hasOwn(params, name))
  if (previous?.returnTo?.location === route.fullPath) {
    editor.value = previous.returnTo
    return
  }
  if (params.file && previous?.kind === 'client' && previous.location === parentPath) {
    readFile(params.file, previous)
    return
  }
  editor.value = null
  if (section.value === 'settings') open('settings')
  else if (key) {
    const index =
      key === 'source'
        ? sourceIndex.value.get(params.source)
        : clientsByTag.value.get(params[key])?.[Number(params.occurrence ?? 1) - 1]
    if (index === undefined) {
      showMessage(key === 'source' ? 'Подписка не найдена' : 'Клиент не найден')
      router.replace({ name: section.value })
      return
    }
    open(key === 'source' ? 'source' : 'client', index, key === 'copy')
  } else if (params.new === 'file') registerFile()
  else if (params.new === 'client' || params.new === 'source') open(params.new)
  if (editor.value) editor.value.location = params.file ? parentPath : route.fullPath
  if (typeof params.file === 'string') readFile(params.file, editor.value)
  else if (!editor.value) focusHeading()
}
watch(() => route.fullPath, restorePage)
watch(section, (key) => {
  query.value = ''
  if (key === 'files' && config.value) refreshFiles()
})
async function read(response) {
  const doc = await response.json()
  config.value = doc
  revision.value = response.headers.get('ETag')
}
async function load() {
  try {
    await read(await request('/api/config'))
    loadError.value = ''
    restorePage()
    await refreshFiles()
  } catch (e) {
    loadError.value = e.message
  }
}
onMounted(load)
function open(kind, index = -1, copy = false) {
  if (busy.value) return
  error.value = ''
  if (kind === 'client') {
    const client = index < 0 ? { tag: '', path: clients.value[0]?.path || '' } : clone(clients.value[index])
    if (copy) {
      const base = client.tag + ' — копия'
      let tag = base,
        i = 2
      while (clients.value.some((c) => c.tag.trim() === tag)) tag = base + ' ' + i++
      client.tag = tag
      delete client.token
    }
    editor.value = {
      kind,
      index: copy ? -1 : index,
      draft: client,
      title: copy ? 'Копия клиента' : index < 0 ? 'Новый клиент' : client.tag,
    }
  } else if (kind === 'source') {
    const source = sources.value[index]
    const tag = source?.tag.trim()
    editor.value = {
      kind,
      index,
      draft: {
        source: clone(source || {}),
        assigned: clients.value.map((client) => Boolean(client.subscriptions?.includes(tag))),
      },
      title: source?.tag || 'Новая общая подписка',
    }
  } else if (kind === 'settings')
    editor.value = {
      kind,
      title: 'Сервер',
      draft: Object.fromEntries(settingsKeys.map((k) => [k, config.value[k]])),
    }
  else editor.value = { kind, index }
  if (isEditing.value) {
    editor.value.initial = JSON.stringify(editor.value.draft)
    if (editingSettings.value) focusHeading()
  }
}
const newTemplate =
  '{\n  "outbounds": [\n    { "type": "selector", "tag": "proxy", "subscriptions": ["*"] }\n  ]\n}\n'

async function readFile(path, returnTo = null) {
  error.value = ''
  editor.value = {
    kind: 'file',
    title: path,
    path,
    draft: { text: '' },
    initial: JSON.stringify({ text: '' }),
    returnTo,
  }
  const entry = editor.value
  try {
    const response = await request('/api/template?' + new URLSearchParams({ path }))
    const file = await response.json()
    if (editor.value !== entry) return
    entry.draft.text = file.exists ? file.text : newTemplate
    entry.initial = JSON.stringify(entry.draft)
    entry.revision = response.headers.get('ETag')
    entry.file = file
  } catch (e) {
    if (editor.value === entry) {
      error.value = e.message
      entry.failed = true
    }
  }
}

function registerFile() {
  error.value = ''
  editor.value = {
    kind: 'registerFile',
    title: 'Добавить шаблон',
    draft: { path: '' },
    initial: JSON.stringify({ path: '' }),
  }
}

async function submitFile() {
  if (busy.value) return
  const entry = editor.value
  if (entry.kind === 'registerFile') {
    const path = entry.draft.path.trim()
    if (!path) {
      error.value = 'Укажите путь к файлу.'
      return
    }
    if (!templatePaths.value.includes(path)) {
      const field = config.value.template_files
      const ok = await save(
        [
          field
            ? { op: 'add', path: '/template_files/-', value: path }
            : { op: 'add', path: '/template_files', value: [path] },
        ],
        false,
      )
      if (!ok) return
    }
    const target = fileLink(path)
    acceptedDestination = router.resolve(target).fullPath
    await router.replace(target)
    return
  }
  if (!entry.file) return
  busy.value = true
  error.value = ''
  try {
    await request('/api/template?' + new URLSearchParams({ path: entry.path }), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'If-Match': entry.revision },
      body: JSON.stringify(entry.draft),
    })
    finishEdit()
    showMessage('Шаблон сохранён')
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

function removeFile(file) {
  const registered = new Set(file.registered)
  const patch = []
  config.value.template_files?.forEach((path, index) => {
    if (registered.has(path.trim())) patch.unshift({ op: 'remove', path: '/template_files/' + index })
  })
  save(patch)
}

function finishEdit() {
  if (editingSettings.value) open('settings')
  else if (editingDialog.value) {
    const parent = parentLocation(route)
    acceptedDestination = parent.fullPath
    if (router.options.history.state.back === parent.fullPath) router.back()
    else router.replace(parent)
  } else editor.value = null
  error.value = ''
}
function dismissEditor() {
  if (!busy.value && (!dirty.value || window.confirm('Закрыть без сохранения изменений?'))) finishEdit()
}
let timer
function showMessage(text) {
  message.value = text
  clearTimeout(timer)
  timer = setTimeout(() => (message.value = ''), 3000)
}
async function save(patch, closeEditor = true) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    if (patch.length)
      await read(
        await request('/api/config', {
          method: 'PATCH',
          headers: { 'Content-Type': 'application/json', 'If-Match': revision.value },
          body: JSON.stringify(patch),
        }),
      )
    await refreshFiles()
    busy.value = false
    if (closeEditor) finishEdit()
    showMessage('Изменения сохранены')
    return true
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
function saveItem(field, value) {
  const i = editor.value.index
  const list = config.value[field] || []
  if (
    field === 'templates' &&
    (i < 0 || value.tag !== list[i].tag) &&
    list.some((v, j) => j !== i && v.tag.trim() === value.tag)
  ) {
    error.value = 'Клиент с таким именем уже существует.'
    return
  }
  const patch =
    i >= 0
      ? changes(list[i], value, '/' + field + '/' + i)
      : config.value[field]
        ? [{ op: 'add', path: '/' + field + '/-', value }]
        : [{ op: 'add', path: '/' + field, value: [value] }]
  if (field === 'subscriptions') {
    const oldTag = list[i]?.tag.trim()
    clients.value.forEach((client, index) => {
      const path = '/templates/' + index + '/subscriptions'
      const position = client.subscriptions?.indexOf(oldTag) ?? -1
      const assigned = editor.value.draft.assigned[index]
      if (position >= 0) {
        if (!assigned) patch.push({ op: 'remove', path: path + '/' + position })
        else if (value.tag !== oldTag)
          patch.push({ op: 'replace', path: path + '/' + position, value: value.tag })
      } else if (assigned) {
        patch.push(
          client.subscriptions
            ? { op: 'add', path: path + '/-', value: value.tag }
            : { op: 'add', path, value: [value.tag] },
        )
      }
    })
  }
  save(patch)
}
async function copyURL(index, tag) {
  try {
    const link = await (
      await request('/api/client-url?' + new URLSearchParams({ index, tag: tag.trim() }))
    ).json()
    try {
      await navigator.clipboard.writeText(link)
      message.value = 'Ссылка скопирована'
      clearTimeout(timer)
      timer = setTimeout(() => (message.value = ''), 3000)
    } catch {
      editor.value = { kind: 'link', link }
    }
  } catch (e) {
    loadError.value = e.message
  }
}
function submitEditor() {
  const { kind, draft } = editor.value
  if (kind === 'file' || kind === 'registerFile') return submitFile()
  if (kind === 'client') {
    const client = clone(draft)
    client.tag = client.tag.trim()
    client.path = client.path.trim()
    if (!client.token?.trim()) delete client.token
    if (client.subscriptions)
      client.subscriptions = client.subscriptions.map((source) =>
        typeof source === 'string' ? source : cleanSource(source),
      )
    saveItem('templates', client)
  } else if (kind === 'source') {
    saveItem('subscriptions', cleanSource(draft.source))
  } else {
    save(
      settingsKeys.flatMap((k) => changes(config.value[k], draft[k] === '' ? undefined : draft[k], '/' + k)),
    )
  }
}
</script>
<template>
  <div class="shell">
    <aside :class="{ expanded: nav }">
      <div class="brand">
        <span class="mark"><Layers3 /></span>
        <b>sbs</b>
      </div>
      <nav aria-label="Основная навигация">
        <RouterLink
          v-for="s in sections"
          :key="s.key"
          :class="{ active: section === s.key }"
          :to="{ name: s.key }"
          @click="nav = false"
        >
          <component :is="s.icon" />
          {{ s.name }}
          <span v-if="config && s.key !== 'settings'">
            {{ s.key === 'clients' ? clients.length : s.key === 'files' ? files.length : sources.length }}
          </span>
        </RouterLink>
      </nav>
      <div class="local">
        <i />
        Локальный редактор
      </div>
    </aside>
    <main>
      <header class="topbar">
        <button class="icon mobile" aria-label="Меню" @click="nav = !nav"><PanelLeft /></button>
        <RouterLink class="home-link" :to="{ name: 'home' }" @click="nav = false">
          <Folder />
          Конфигурация
        </RouterLink>
        <template v-if="current">
          <ChevronRight />
          <b>{{ current.name }}</b>
        </template>
        <ThemeToggle />
      </header>
      <div class="content">
        <div class="heading">
          <div>
            <h1 tabindex="-1" ref="heading">{{ current?.name || 'Конфигурация' }}</h1>
            <p v-if="current && section !== 'settings'">{{ current.description }}</p>
          </div>
          <button
            v-if="config && current && section !== 'settings'"
            class="primary"
            @click="router.push(itemLink(section === 'files' ? 'file' : onClients ? 'client' : 'source'))"
          >
            <Plus />
            {{
              onClients ? 'Добавить клиента' : section === 'files' ? 'Добавить шаблон' : 'Добавить подписку'
            }}
          </button>
        </div>
        <section v-if="section === 'home'" class="section-links" aria-label="Разделы конфигурации">
          <RouterLink v-for="s in sections" :key="s.key" class="section-link" :to="{ name: s.key }">
            <component :is="s.icon" aria-hidden="true" />
            <span><strong>{{ s.name }}</strong><small>{{ s.description }}</small></span>
            <ChevronRight aria-hidden="true" />
          </RouterLink>
        </section>
        <div v-else-if="loadError" class="error" role="alert">
          {{ loadError }}
          <button @click="load">Обновить</button>
        </div>
        <p v-else-if="!config">Загружаем конфигурацию…</p>
        <form v-else-if="editingSettings" class="edit-page" @submit.prevent="submitEditor">
          <fieldset :disabled="busy" class="edit-content">
            <section class="panel edit-section">
              <h2>Параметры сервера</h2>
              <div class="fields">
                <label v-for="k in settingsKeys" :key="k">
                  {{ settingsLabels[k] }}
                  <input
                    v-model="editor.draft[k]"
                    :type="k === 'port' ? 'number' : 'text'"
                    min="0"
                    max="65535"
                  />
                </label>
              </div>
            </section>
          </fieldset>
          <EditorActions
            :busy="busy"
            :dirty="dirty"
            :error="error"
            :cancel-disabled="!dirty"
            :save-disabled="!dirty"
            @cancel="finishEdit"
          >
            Сохранить
          </EditorActions>
        </form>
        <template v-else-if="section === 'files'">
          <div v-if="filesError" class="error" role="alert">
            {{ filesError }}
            <button @click="refreshFiles">Обновить</button>
          </div>
          <TemplateList
            v-else
            :files="files"
            :file-link="fileLink"
            @remove="
              (file) => {
                error = ''
                editor = { kind: 'removeFile', file }
              }
            "
          />
        </template>
        <section v-else class="panel">
          <div class="list-tools">
            <h2>
              {{ onClients ? 'Все клиенты' : 'Общие подписки' }}
              <span class="count">{{ onClients ? clients.length : sources.length }}</span>
            </h2>
            <div class="search">
              <Search />
              <input
                v-model="query"
                :aria-label="onClients ? 'Найти клиента' : 'Найти подписку'"
                :placeholder="onClients ? 'Найти клиента…' : 'Найти подписку…'"
              />
            </div>
          </div>
          <div class="scroll entity-list">
            <table role="table">
              <thead>
                <tr>
                  <th>{{ onClients ? 'Клиент' : 'Подписка' }}</th>
                  <th>{{ onClients ? 'Подписки' : 'Клиенты' }}</th>
                  <th>{{ onClients ? 'Шаблон' : 'Исключения' }}</th>
                  <th><span class="sr">Действия</span></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="{ item, i, users, filters } in rows" :key="i">
                  <td>
                    <RouterLink class="name-button" :to="itemLink(onClients ? 'client' : 'source', i)">
                      <span class="avatar" :data-tone="i % 4" aria-hidden="true">
                        <template v-if="onClients">{{ [...item.tag][0]?.toUpperCase() }}</template>
                        <Radio v-else />
                      </span>
                      <span>
                        {{ item.tag }}
                        <small v-if="!onClients">{{ endpoint(item.url) }}</small>
                      </span>
                    </RouterLink>
                  </td>
                  <td v-if="onClients" class="list-field">
                    <span class="field-caption" aria-hidden="true">Подписки</span>
                    <div class="chips">
                      <template v-for="(s, j) in (item.subscriptions || []).slice(0, 3)" :key="j">
                        <button
                          v-if="typeof s === 'string' && sourceIndex.has(s)"
                          class="chip"
                          @click="router.push(itemLink('source', sourceIndex.get(s)))"
                        >
                          <Link2 />
                          {{ s }}
                        </button>
                        <span v-else class="chip">{{ subscriptionName(s) }}</span>
                      </template>
                      <small v-if="item.subscriptions?.length > 3">
                        +{{ item.subscriptions.length - 3 }}
                      </small>
                      <span v-if="!item.subscriptions?.length" class="muted">—</span>
                    </div>
                  </td>
                  <td v-else class="list-field">
                    <span class="field-caption" aria-hidden="true">Клиенты</span>
                    <div class="chips">
                      <button
                        v-for="c in users.slice(0, 3)"
                        :key="c.index"
                        class="chip client-chip"
                        @click="router.push(itemLink('client', c.index))"
                      >
                        {{ c.name }}
                      </button>
                      <small v-if="users.length > 3">+{{ users.length - 3 }}</small>
                      <span v-if="!users.length" class="muted">—</span>
                    </div>
                  </td>
                  <td v-if="onClients" class="list-field">
                    <span class="field-caption" aria-hidden="true">Шаблон</span>
                    <button class="chip path" @click="router.push(fileLink(item.path.trim()))">
                      <FileJson2 />
                      {{ item.path }}
                    </button>
                  </td>
                  <td v-else class="list-field">
                    <span class="field-caption" aria-hidden="true">Исключения</span>
                    <div class="chips">
                      <span v-for="(label, j) in filters.slice(0, 3)" :key="j" class="chip">
                        {{ label }}
                      </span>
                      <small v-if="filters.length > 3">+{{ filters.length - 3 }}</small>
                      <span v-if="!filters.length" class="muted">—</span>
                    </div>
                  </td>
                  <td>
                    <div class="actions">
                      <button
                        class="icon"
                        :title="onClients ? 'Редактировать клиента' : 'Редактировать подписку'"
                        :aria-label="onClients ? 'Редактировать клиента' : 'Редактировать подписку'"
                        @click="router.push(itemLink(onClients ? 'client' : 'source', i))"
                      >
                        <Pencil />
                      </button>
                      <button
                        v-if="onClients"
                        class="icon"
                        title="Скопировать ссылку на конфиг"
                        aria-label="Скопировать ссылку на конфиг"
                        @click="copyURL(i, item.tag)"
                      >
                        <Link2 />
                      </button>
                      <button
                        v-if="onClients"
                        class="icon"
                        title="Копировать клиента"
                        aria-label="Копировать клиента"
                        @click="router.push(itemLink('client', i, true))"
                      >
                        <Copy />
                      </button>
                      <button
                        class="icon"
                        :disabled="onClients ? clients.length === 1 : users.length > 0"
                        :title="
                          onClients && clients.length === 1
                            ? 'Нужен хотя бы один клиент'
                            : !onClients && users.length
                              ? 'Сначала отключите подписку у клиентов'
                              : 'Удалить'
                        "
                        aria-label="Удалить"
                        @click="open('delete', i)"
                      >
                        <Trash2 />
                      </button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-if="!rows.length" class="empty">
            {{ query ? 'Совпадений нет.' : onClients ? 'Клиентов пока нет.' : 'Общих подписок пока нет.' }}
          </p>
        </section>
      </div>
    </main>
  </div>
  <Modal
    v-if="editingDialog"
    :key="editor.kind"
    class="entity-dialog"
    :class="{ 'template-dialog': editor.kind === 'file' }"
    :title="editor.title"
    :busy="busy"
    @close="dismissEditor"
  >
    <form class="entity-form" @submit.prevent="submitEditor">
      <template v-if="editor.kind === 'file'">
        <TemplateEditor
          v-if="editor.file"
          :inert="busy"
          :draft="editor.draft"
          :clients="editor.file.clients"
          :exists="editor.file.exists"
        />
        <p v-else-if="!editor.failed" class="hint">Загружаем шаблон…</p>
      </template>
      <div v-else class="editor-scroll" :inert="busy">
        <fieldset :disabled="busy" class="edit-content">
          <ClientEditor
            v-if="editor.kind === 'client'"
            :client="editor.draft"
            :shared="sources"
            :paths="templatePaths"
            @edit-template="router.push(fileLink($event, true))"
          />
          <section v-else-if="editor.kind === 'registerFile'" class="fields">
            <label>
              Путь к файлу
              <input v-model="editor.draft.path" required placeholder="templates/shared.json" />
            </label>
            <p class="hint">
              Укажите существующий файл или путь для нового шаблона. Относительные пути отсчитываются от
              рабочего каталога sbs.
            </p>
          </section>
          <SourceEditor
            v-else-if="editor.kind === 'source'"
            :source="editor.draft.source"
            :clients="clients"
            :assigned="editor.draft.assigned"
          />
        </fieldset>
      </div>
      <EditorActions
        :busy="busy"
        :dirty="dirty"
        :error="error"
        :save-disabled="
          (editor.kind === 'file' && !editor.file) ||
          (editor.index !== -1 && !dirty && editor.file?.exists !== false)
        "
        @cancel="finishEdit"
      >
        {{
          {
            client: 'Сохранить клиента',
            source: 'Сохранить подписку',
            file: 'Сохранить',
            registerFile: 'Добавить и открыть',
          }[editor.kind]
        }}
      </EditorActions>
    </form>
  </Modal>
  <Modal v-if="editor?.kind === 'link'" title="Ссылка на конфиг" @close="editor = null">
    <div class="dialog-body">
      <input
        :value="editor.link"
        readonly
        aria-label="Ссылка на конфиг"
        @focus="$event.target.select()"
      />
    </div>
  </Modal>
  <Modal
    v-if="editor?.kind === 'removeFile'"
    title="Убрать шаблон из списка?"
    :busy="busy"
    @close="editor = null"
  >
    <div class="dialog-body">
      <p>Файл {{ editor.file.path }} останется на диске.</p>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
    </div>
    <footer>
      <button :disabled="busy" @click="editor = null">Отмена</button>
      <button class="danger" :disabled="busy" @click="removeFile(editor.file)">Убрать из списка</button>
    </footer>
  </Modal>
  <Modal v-if="editor?.kind === 'delete'" title="Подтвердите удаление" :busy="busy" @close="editor = null">
    <div class="dialog-body">
      <p>
        Удалить {{ onClients ? 'клиента' : 'подписку' }} «{{
          (onClients ? clients : sources)[editor.index].tag
        }}»?
      </p>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
    </div>
    <footer>
      <button :disabled="busy" @click="editor = null">Отмена</button>
      <button
        class="danger"
        :disabled="busy"
        @click="
          save([
            { op: 'remove', path: '/' + (onClients ? 'templates' : 'subscriptions') + '/' + editor.index },
          ])
        "
      >
        Удалить
      </button>
    </footer>
  </Modal>
  <div v-if="message" class="toast" role="status">
    <Check />
    {{ message }}
  </div>
</template>
