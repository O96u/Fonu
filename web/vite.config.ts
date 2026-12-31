import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const pkg = JSON.parse(readFileSync(new URL('./package.json', import.meta.url), 'utf-8')) as { version: string }

const manualOnly = process.env.FONU_EDITION === 'store'

export default defineConfig({
  // Exclude the component modules and their private-key parsers from store chunks.
  resolve: {
    alias: manualOnly ? [{
      find: /^\.\.\/components\/(SSHHostManager|CertExportFields)\.vue$/,
      replacement: fileURLToPath(new URL('./src/components/ManualDeployment.vue', import.meta.url)),
    }] : [],
  },
  plugins: [
    manualOnly && {
      name: 'fonu-store-certificate-template',
      enforce: 'pre',
      transform(source, id) {
        if (!id.endsWith('/CertificatesView.vue')) return
        // Strip full-only controls before Vue generates render functions.
        const code = source.replace(/<!-- full-only -->[\s\S]*?<!-- \/full-only -->/g, '')
        if (/<!-- \/?full-only -->/.test(code)) this.error('Unpaired full-only block')
        return { code, map: null }
      },
    },
    vue(),
  ],
  define: {
    __MANUAL_DEPLOYMENT__: JSON.stringify(manualOnly),
    __APP_VERSION__: JSON.stringify(process.env.VITE_APP_VERSION || pkg.version),
  },
  server: {
    port: 5173,
    allowedHosts: true,
    proxy: {
      '/api': {
        target: 'http://localhost:6893',
        configure(proxy) {
          proxy.on('proxyRes', (proxyRes, req) => {
            if (req.url?.includes('/stream')) {
              proxyRes.headers['cache-control'] = 'no-cache'
              proxyRes.headers['x-accel-buffering'] = 'no'
            }
          })
        },
      },
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    rollupOptions: {
      output: {
        manualChunks(id) {
          const path = id.replace(/\\/g, '/')
          if (!path.includes('/node_modules/')) return
          // Let Rollup split chart features by their actual import graph.
          if (/\/node_modules\/(@codemirror\/|@lezer\/|codemirror\/|vue-codemirror\/)/.test(path)) return 'editor'
        },
      },
    },
  },
})
