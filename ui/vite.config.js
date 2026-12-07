import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { readFileSync } from 'node:fs'

export default defineConfig({
  plugins: [
    vue(),
    {
      name: 'runtime-licenses',
      generateBundle() {
        const packages = [
          'vue/LICENSE',
          'vue-router/LICENSE',
          ...[
            '@codemirror/commands',
            '@codemirror/lang-json',
            '@codemirror/language',
            '@codemirror/state',
            '@codemirror/streamparser',
            '@codemirror/view',
            '@lezer/common',
            '@lezer/highlight',
            '@lezer/json',
            '@lezer/lr',
            '@marijn/find-cluster-break',
            'crelt',
            'style-mod',
            'w3c-keyname',
          ].map((name) => name + '/LICENSE'),
          '@lucide/vue/LICENSE',
          '@fontsource-variable/inter/LICENSE',
          'country-flag-emoji-polyfill/LICENSE.md',
        ]
        const source = packages
          .map(
            (name) =>
              name + '\n\n' + readFileSync(new URL('./node_modules/' + name, import.meta.url), 'utf8'),
          )
          .join('\n\n')
        this.emitFile({ type: 'asset', fileName: 'licenses.txt', source })
      },
    },
  ],
  build: { outDir: '../cmd/sbs/web', emptyOutDir: true },
})
