<script setup>
import { computed, onMounted, ref } from 'vue'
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
  Monitor,
  FileJson2,
  Check,
  PanelLeft,
  Link2,
  Folder,
} from '@lucide/vue'
import ClientEditor from './ClientEditor.vue'
import SourceEditor from './SourceEditor.vue'
import Modal from './Modal.vue'
import { changes, clone, endpoint, request } from './config'
const sections = [
  { key: 'clients', name: 'Клиенты', icon: UsersRound },
  { key: 'sources', name: 'Подписки', icon: Radio },
  { key: 'settings', name: 'Сервер', icon: Settings2 },
]
const section = ref('clients'),
  config = ref(null),
  revision = ref(''),
  query = ref(''),
  editor = ref(null),
  busy = ref(false),
  error = ref(''),
  loadError = ref(''),
  message = ref(''),
  nav = ref(false)
const clients = computed(() => config.value?.templates || [])
const sources = computed(() => config.value?.subscriptions || [])
const current = computed(() => sections.find((item) => item.key === section.value))
const onClients = computed(() => section.value === 'clients')
const uses = (tag) => clients.value.filter((c) => c.subscriptions?.includes(tag.trim())).length
const itemName = (s) => (typeof s === 'string' ? s : s.tag || endpoint(s.url))
const rows = computed(() =>
  (onClients.value ? clients.value : sources.value)
    .map((item, i) => ({ item, i }))
    .filter(({ item }) => {
      const parts = onClients.value
        ? [item.tag, item.path, ...(item.subscriptions || []).map(itemName)]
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
function navigate(key) {
  section.value = key
  query.value = ''
  nav.value = false
}
async function read(response) {
  const doc = await response.json()
  config.value = doc
  revision.value = response.headers.get('ETag')
}
async function load() {
  try {
    await read(await request('/api/config'))
    loadError.value = ''
  } catch (e) {
    loadError.value = e.message
  }
}
onMounted(load)
function open(kind, index = -1, copy = false) {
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
      client,
      title: copy ? 'Копия клиента' : index < 0 ? 'Новый клиент' : 'Редактировать клиента',
    }
  } else if (kind === 'source')
    editor.value = {
      kind,
      index,
      source: sources.value[index] || {},
      title: index < 0 ? 'Новая общая подписка' : 'Редактировать подписку',
    }
  else if (kind === 'settings')
    editor.value = { kind, data: Object.fromEntries(settingsKeys.map((k) => [k, config.value[k]])) }
  else editor.value = { kind, index }
}
let timer
async function save(patch) {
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
    editor.value = null
    message.value = 'Изменения сохранены'
    clearTimeout(timer)
    timer = setTimeout(() => (message.value = ''), 3000)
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
  if (i < 0) {
    save(
      config.value[field]
        ? [{ op: 'add', path: '/' + field + '/-', value }]
        : [{ op: 'add', path: '/' + field, value: [value] }],
    )
    return
  }
  const patch = changes(list[i], value, '/' + field + '/' + i)
  if (field === 'subscriptions' && list[i].tag !== value.tag) {
    clients.value.forEach((client, j) =>
      (client.subscriptions || []).forEach((sub, k) => {
        if (sub === list[i].tag.trim())
          patch.push({ op: 'replace', path: '/templates/' + j + '/subscriptions/' + k, value: value.tag })
      }),
    )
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
function saveSettings() {
  const patch = settingsKeys.flatMap((k) =>
    changes(config.value[k], editor.value.data[k] === '' ? undefined : editor.value.data[k], '/' + k),
  )
  save(patch)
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
        <button
          v-for="s in sections"
          :key="s.key"
          :class="{ active: section === s.key }"
          @click="navigate(s.key)"
        >
          <component :is="s.icon" />
          {{ s.name }}
          <span v-if="config && s.key !== 'settings'">
            {{ s.key === 'clients' ? clients.length : sources.length }}
          </span>
        </button>
      </nav>
      <div class="local">
        <i />
        Локальный редактор
      </div>
    </aside>
    <main>
      <header class="topbar">
        <button class="icon mobile" aria-label="Меню" @click="nav = !nav"><PanelLeft /></button>
        <Folder />
        Конфигурация
        <ChevronRight />
        <b>{{ current.name }}</b>
      </header>
      <div class="content">
        <div class="heading">
          <div>
            <h1>{{ current.name }}</h1>
            <p>
              {{
                onClients
                  ? 'Шаблоны и подписки для каждого клиента.'
                  : section === 'sources'
                    ? 'Общие источники прокси для ваших клиентов.'
                    : 'Параметры публичного сервера конфигураций.'
              }}
            </p>
          </div>
          <button
            v-if="config"
            class="primary"
            @click="open(onClients ? 'client' : section === 'sources' ? 'source' : 'settings')"
          >
            <component :is="section === 'settings' ? Pencil : Plus" />
            {{ onClients ? 'Добавить клиента' : section === 'sources' ? 'Добавить подписку' : 'Изменить' }}
          </button>
        </div>
        <div v-if="loadError" class="error" role="alert">
          {{ loadError }}
          <button @click="load">Обновить</button>
        </div>
        <p v-else-if="!config">Загружаем конфигурацию…</p>
        <section v-else-if="section === 'settings'" class="panel settings">
          <h2>
            <Monitor />
            Настройки сервера
          </h2>
          <dl>
            <template v-for="k in settingsKeys" :key="k">
              <dt>{{ settingsLabels[k] }}</dt>
              <dd>{{ config[k] ?? 'Из параметров запуска' }}</dd>
            </template>
          </dl>
          <p class="hint">Параметры запуска sbs имеют приоритет над значениями файла.</p>
        </section>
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
          <div class="scroll">
            <table>
              <thead>
                <tr>
                  <th>{{ onClients ? 'Клиент' : 'Подписка' }}</th>
                  <th>{{ onClients ? 'Подписки' : 'Клиенты' }}</th>
                  <th>{{ onClients ? 'Шаблон' : 'Исключения' }}</th>
                  <th><span class="sr">Действия</span></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="{ item, i } in rows" :key="i">
                  <td>
                    <button class="name-button" @click="open(onClients ? 'client' : 'source', i)">
                      <span class="avatar" :class="'tone' + (i % 4)">
                        <template v-if="onClients">{{ [...item.tag][0]?.toUpperCase() }}</template>
                        <Radio v-else />
                      </span>
                      <span>
                        {{ item.tag }}
                        <small v-if="!onClients">{{ endpoint(item.url) }}</small>
                      </span>
                    </button>
                  </td>
                  <td v-if="onClients">
                    <div class="chips">
                      <span v-for="(s, j) in (item.subscriptions || []).slice(0, 3)" :key="j" class="chip">
                        <Link2 v-if="typeof s === 'string'" />
                        {{ itemName(s) }}
                      </span>
                      <small v-if="item.subscriptions?.length > 3">
                        +{{ item.subscriptions.length - 3 }}
                      </small>
                      <span v-if="!item.subscriptions?.length" class="muted">—</span>
                    </div>
                  </td>
                  <td v-else>{{ uses(item.tag) }}</td>
                  <td v-if="onClients">
                    <span class="path">
                      <FileJson2 />
                      {{ item.path }}
                    </span>
                  </td>
                  <td v-else>
                    {{
                      ['exclude', 'exclude_nodes', 'exclude_protocols', 'exclude_countries'].reduce(
                        (n, k) => n + (item[k]?.length || 0),
                        0,
                      )
                    }}
                  </td>
                  <td>
                    <div class="actions">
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
                        @click="open('client', i, true)"
                      >
                        <Copy />
                      </button>
                      <button
                        class="icon"
                        title="Редактировать"
                        aria-label="Редактировать"
                        @click="open(onClients ? 'client' : 'source', i)"
                      >
                        <Pencil />
                      </button>
                      <button
                        class="icon"
                        :disabled="onClients ? clients.length === 1 : uses(item.tag) > 0"
                        :title="
                          onClients && clients.length === 1
                            ? 'Нужен хотя бы один клиент'
                            : !onClients && uses(item.tag)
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
  <ClientEditor
    v-if="editor?.kind === 'client'"
    v-bind="editor"
    :shared="sources"
    :busy="busy"
    :error="error"
    @close="editor = null"
    @save="saveItem('templates', $event)"
  />
  <SourceEditor
    v-if="editor?.kind === 'source'"
    v-bind="editor"
    :busy="busy"
    :error="error"
    @close="editor = null"
    @save="saveItem('subscriptions', $event)"
  />
  <Modal v-if="editor?.kind === 'settings'" title="Настройки сервера" :busy="busy" @close="editor = null">
    <form @submit.prevent="saveSettings">
      <div class="dialog-body">
        <label v-for="k in settingsKeys" :key="k">
          {{ settingsLabels[k] }}
          <input v-model="editor.data[k]" :type="k === 'port' ? 'number' : 'text'" min="0" max="65535" />
        </label>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
      </div>
      <footer>
        <button type="button" :disabled="busy" @click="editor = null">Отмена</button>
        <button class="primary" :disabled="busy">Сохранить</button>
      </footer>
    </form>
  </Modal>
  <Modal v-if="editor?.kind === 'link'" title="Ссылка на конфиг" @close="editor = null">
    <div class="dialog-body">
      <input
        :value="editor.link"
        readonly
        autofocus
        aria-label="Ссылка на конфиг"
        @focus="$event.target.select()"
      />
    </div>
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
