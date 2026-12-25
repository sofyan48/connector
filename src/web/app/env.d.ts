import 'vue-router'

declare module 'vue-router' {
  interface RouteMeta {
    title?: string
    /** Can be opened without a session */
    public?: boolean
  }
}
