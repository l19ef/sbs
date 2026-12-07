<script setup>
import { computed, ref } from 'vue'
import { ChevronDown, SlidersHorizontal } from '@lucide/vue'
import Filters from './Filters.vue'
import { filterLabels } from './config'
const props = defineProps({
  source: Object,
  client: Object,
  personal: Boolean,
  clients: Array,
  assigned: Array,
})
const clientQuery = ref('')
const visibleClients = computed(() => {
  const query = clientQuery.value.trim().toLowerCase()
  return (props.clients || [])
    .map((client, index) => ({ client, index }))
    .filter(({ client }) => [client.tag, client.path].some((value) => value.toLowerCase().includes(query)))
})
const showFilters = ref(false)
const labels = computed(() => filterLabels(props.source))
</script>

<template>
  <div class="source-fields">
    <div class="fields">
      <div class="source-address">
        <label>
          {{ personal ? 'Название (необязательно)' : 'Название подписки' }}
          <input v-model="source.tag" :required="!personal" placeholder="Например, Europe" />
        </label>
        <label>
          URL подписки
          <input type="url" required v-model.trim="source.url" placeholder="https://" />
        </label>
      </div>
      <div class="columns">
        <label>
          Формат
          <select v-model="source.format">
            <option :value="undefined">Автоматически</option>
            <option value="auto" v-if="source.format === 'auto'">auto</option>
            <option value="uri">URI</option>
            <option value="clash">Clash YAML</option>
          </select>
        </label>
        <label>
          Кодировка
          <select v-model="source.encoding">
            <option :value="undefined">Автоматически</option>
            <option value="auto" v-if="source.encoding === 'auto'">auto</option>
            <option value="plain">Обычный текст</option>
            <option value="base64">Base64</option>
          </select>
        </label>
      </div>
      <label class="check-line">
        <input type="checkbox" v-model="source.emojify" />
        Добавлять флаги стран к названиям узлов
      </label>
    </div>
    <section v-if="!personal" class="fields" aria-label="Клиенты подписки">
      <div class="section-head">
        <h3>Клиенты</h3>
        <span class="count">{{ assigned.filter(Boolean).length }} / {{ clients.length }}</span>
      </div>
      <input
        v-if="clients.length > 6"
        v-model="clientQuery"
        aria-label="Поиск клиента"
        placeholder="Найти клиента"
      />
      <div class="assignment-list">
        <label v-for="{ client: item, index } in visibleClients" :key="index" class="assignment">
          <input type="checkbox" v-model="assigned[index]" />
          <span
            >{{ item.tag }}<small>{{ item.path }}</small></span
          >
        </label>
        <p v-if="!visibleClients.length" class="hint">Совпадений нет.</p>
      </div>
    </section>
    <div class="filter-block">
      <div class="section-head">
        <h3>
          <SlidersHorizontal />
          Исключения
        </h3>
        <button type="button" class="quiet" :aria-expanded="showFilters" @click="showFilters = !showFilters">
          {{ showFilters ? 'Свернуть' : 'Настроить' }}
          <ChevronDown :class="{ turned: showFilters }" />
        </button>
      </div>
      <div v-if="labels.length" class="chips">
        <span v-for="(label, i) in labels" :key="i" class="chip">{{ label }}</span>
      </div>
      <p v-else-if="!showFilters" class="hint">Исключений нет</p>
      <div v-if="showFilters" class="fields"><Filters :source="source" :client="client" /></div>
    </div>
  </div>
</template>
