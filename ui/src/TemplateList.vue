<script setup>
import { computed, ref } from 'vue'
import { FileJson2, Pencil, Search, Trash2 } from '@lucide/vue'
const props = defineProps({ files: Array, fileLink: Function })
defineEmits(['remove'])
const query = ref('')
const rows = computed(() =>
  props.files.filter((f) =>
    [f.path, ...f.clients].join(' ').toLowerCase().includes(query.value.toLowerCase().trim()),
  ),
)
</script>
<template>
  <section class="panel">
    <div class="list-tools">
      <h2>
        Файлы шаблонов
        <span class="count">{{ files.length }}</span>
      </h2>
      <div class="search">
        <Search />
        <input v-model="query" aria-label="Найти шаблон" placeholder="Путь или имя клиента" />
      </div>
    </div>
    <div class="scroll">
      <table>
        <thead>
          <tr>
            <th>Файл шаблона</th>
            <th>Клиенты</th>
            <th><span class="sr">Действия</span></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(file, i) in rows" :key="file.path">
            <td>
              <RouterLink class="name-button" :to="fileLink(file.path)">
                <span class="avatar" :class="'tone' + (i % 4)"><FileJson2 /></span>
                {{ file.path }}
              </RouterLink>
            </td>
            <td>
              <div class="chips">
                <span v-for="(name, i) in file.clients" :key="i" class="chip">{{ name }}</span>
                <span v-if="!file.clients.length" class="muted">—</span>
              </div>
            </td>
            <td>
              <div class="actions">
                <button
                  class="icon"
                  title="Редактировать шаблон"
                  aria-label="Редактировать шаблон"
                  @click="$router.push(fileLink(file.path))"
                >
                  <Pencil />
                </button>
                <button
                  class="icon"
                  aria-label="Убрать шаблон из списка"
                  :disabled="file.clients.length > 0"
                  :title="
                    file.clients.length ? 'Сначала выберите другой шаблон у клиентов' : 'Убрать из списка'
                  "
                  @click="$emit('remove', file)"
                >
                  <Trash2 />
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="!rows.length" class="empty">{{ query ? 'Совпадений нет.' : 'Шаблонов пока нет.' }}</p>
  </section>
</template>
