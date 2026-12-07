<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import { json } from '@codemirror/lang-json'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { EditorView, keymap, lineNumbers } from '@codemirror/view'
import { tags } from '@lezer/highlight'
import { request } from './config'
const props = defineProps({ draft: Object, clients: Array, exists: Boolean, path: String })
const editorHost = ref(null)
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
      EditorView.contentAttributes.of({ 'aria-labelledby': 'template-json-label', spellcheck: 'false' }),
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
  <section class="panel edit-section">
    <div class="section-head">
      <h2>Содержимое шаблона</h2>
      <span class="path">{{ path }}</span>
    </div>
    <div v-if="clients.length" class="template-users">
      <span class="hint">Изменения применятся к клиентам</span>
      <div class="chips">
        <span v-for="(tag, i) in clients" :key="i" class="chip">{{ tag }}</span>
      </div>
    </div>
    <p v-else class="hint">Этот шаблон пока не назначен клиентам.</p>
    <p v-if="!exists" class="hint">Файл будет создан при сохранении.</p>
    <div class="section-head">
      <span id="template-json-label">JSON шаблона</span>
      <button type="button" class="quiet" :disabled="formatting" @click="format">Форматировать</button>
    </div>
    <div ref="editorHost" class="template-code" />
    <p v-if="formatError" class="error" role="alert">{{ formatError }}</p>
  </section>
</template>
