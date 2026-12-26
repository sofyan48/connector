export interface PluginSpec {
  id: string
  name: string
  author: string
  author_contact: string
  description: string
  url: string
  /** 0 is a router, which can handle requests of hosts */
  type: number
  version_major: number
  version_minor: number
  version_patch: number
  static_capture_paths: { capture_path: string }[] | null
  static_capture_ingress: string
  dynamic_capture_sniff: string
  dynamic_capture_ingress: string
  ui_path: string
  subscription_path: string
  subscriptions_events: Record<string, string> | null
  permitted_api_endpoints: { method: string, endpoint: string, reason: string }[] | null
}
export interface Plugin { RootDir: string, Spec: PluginSpec, Enabled: boolean, AssignedPort: number, SupportHotRebuild: boolean }

/** Starting and building can take a while */
export const pluginTimeout = 5 * 60_000

export const pluginIcon = (id: string) => `/api/plugins/icon?plugin_id=${encodeURIComponent(id)}`
export const pluginPath = (id: string) => `/plugins/${encodeURIComponent(id)}`
export const pluginVersion = (spec: PluginSpec) => `${spec.version_major}.${spec.version_minor}.${spec.version_patch}`
export const pluginType = (spec: PluginSpec) => spec.type === 0 ? 'Router' : 'Utilities'
