/// <reference types="vite/client" />

declare const __MANUAL_DEPLOYMENT__: boolean
declare const __APP_VERSION__: string

declare module '*.png' {
  const src: string
  export default src
}

declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<Record<string, unknown>, Record<string, unknown>, unknown>
  export default component
}
