<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import { json } from '@codemirror/lang-json'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { EditorView, keymap, lineNumbers } from '@codemirror/view'
import { tags } from '@lezer/highlight'
import { request } from './config'
const props = defineProps({ draft: Object, clients: Array, exists: Boolean })
const editorHost = ref(null)
const showClients = ref(false)
function toggleClients(event) {
  event.currentTarget.focus()
  showClients.value = !showClients.value
}
function dismissClients(event) {
  if (showClients.value) {
    event.preventDefault()
    event.stopPropagation()
    showClients.value = false
  }
}
let view
onMounted(() => {
  view = new EditorView({
    parent: editorHost.value,
    doc: props.draft.text,
    extensions: [
      json(),
      EditorView.cspNonce.of(document.querySelector('meta[name="editor-style"]')?.nonce || ''),
      syntaxHighlighting(
        HighlightStyle.define([
          { tag: tags.propertyName, color: 'var(--accent)' },
          { tag: tags.string, color: 'light-dark(#166345, #95deb5)' },
          { tag: tags.number, color: 'light-dark(#9b4818, #f3bb91)' },
          { tag: [tags.bool, tags.null], color: 'light-dark(#374b5e, #c0d0de)' },
        ]),
      ),
      lineNumbers(),
      history(),
      keymap.of([...defaultKeymap, ...historyKeymap]),
      EditorView.contentAttributes.of({ 'aria-label': 'JSON шаблона', spellcheck: 'false' }),
      EditorView.updateListener.of((update) => {
        if (update.docChanged) {
          props.draft.text = update.state.doc.toString()
          formatError.value = ''
        }
      }),
    ],
  })
})
onBeforeUnmount(() => view?.destroy())
const formatting = ref(false)
const formatError = ref('')
async function format() {
  const text = props.draft.text
  formatting.value = true
  formatError.value = ''
  try {
    const response = await request('/api/template/format', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ text }),
    })
    const formatted = await response.text()
    if (props.draft.text === text) {
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: formatted } })
    }
  } catch (e) {
    formatError.value = e.message
  } finally {
    formatting.value = false
  }
}
</script>
<template>
  <div class="template-workspace">
    <div class="template-tools">
      <div v-if="clients.length" class="template-clients">
        <button
          type="button"
          class="quiet"
          :title="showClients ? undefined : clients.join(', ')"
          :aria-expanded="showClients"
          @click="toggleClients"
          @blur="showClients = false"
          @keydown.esc="dismissClients"
        >
          Клиенты · {{ clients.length }}
        </button>
        <span v-if="showClients" class="client-tip">{{ clients.join(', ') }}</span>
      </div>
      <span v-if="!exists" class="hint">Новый файл</span>
      <button type="button" class="quiet" :disabled="formatting" @click="format">Форматировать</button>
    </div>
    <div ref="editorHost" class="template-code" />
    <p v-if="formatError" class="error" role="alert">{{ formatError }}</p>
  </div>
</template>
