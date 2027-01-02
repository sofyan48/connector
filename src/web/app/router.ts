import { createRouter, createWebHashHistory } from 'vue-router'
import { setUnauthorizedHandler } from '@/lib/api'
import { useSessionStore } from '@/stores/session'

// Hash routes, as Connector only serves files that exist
export const router = createRouter({
  history: createWebHashHistory(),
  // A tab of the same page keeps its position
  scrollBehavior: (to, from, saved) => saved ?? (to.matched.at(-1) === from.matched.at(-1) && to.params.name === from.params.name && to.params.id === from.params.id ? false : { top: 0 }),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/LoginView.vue'),
      meta: { title: 'Log in', public: true },
    },
    {
      path: '/',
      component: () => import('@/layouts/AppLayout.vue'),
      children: [
        {
          path: '',
          name: 'dashboard',
          component: () => import('@/views/DashboardView.vue'),
          meta: { title: 'Dashboard' },
        },
        { path: 'hosts', component: () => import('@/views/hosts/HostListView.vue'), meta: { title: 'Hosts' } },
        { path: 'hosts/new', component: () => import('@/views/hosts/NewHostView.vue'), meta: { title: 'New Proxy Rule' } },
        { path: 'hosts/:name/:tab?', component: () => import('@/views/hosts/HostView.vue'), props: true, meta: { title: 'Host' } },
        { path: 'virtual-directories', component: () => import('@/views/hosts/VdirView.vue'), meta: { title: 'Virtual Directory' } },
        { path: 'streams', component: () => import('@/views/proxy/StreamView.vue'), meta: { title: 'Stream Proxy' } },
        { path: 'redirections', component: () => import('@/views/proxy/RedirectionView.vue'), meta: { title: 'Redirection' } },
        { path: 'default-site', component: () => import('@/views/proxy/DefaultSiteView.vue'), meta: { title: 'Default Site' } },
        { path: 'ingress', component: () => import('@/views/proxy/IngressView.vue'), meta: { title: 'Ingress' } },
        { path: 'certificates', component: () => import('@/views/certificates/CertificatesView.vue'), meta: { title: 'TLS / SSL' } },
        { path: 'acme', component: () => import('@/views/certificates/AcmeView.vue'), meta: { title: 'ACME' } },
        { path: 'mtls', component: () => import('@/views/certificates/MtlsView.vue'), meta: { title: 'mTLS' } },
        { path: 'access', component: () => import('@/views/security/AccessView.vue'), meta: { title: 'Access Control' } },
        { path: 'trusted-proxies', component: () => import('@/views/security/TrustedProxyView.vue'), meta: { title: 'Trusted Proxy' } },
        { path: 'sso', component: () => import('@/views/security/SsoView.vue'), meta: { title: 'SSO / OAuth2' } },
        { path: 'scan-protection', component: () => import('@/views/security/ScanProtectionView.vue'), meta: { title: 'Scan Protection' } },
        { path: 'security-events', component: () => import('@/views/security/SecurityEventsView.vue'), meta: { title: 'Security Events' } },
        { path: 'security-events/:id', component: () => import('@/views/security/SecurityEventView.vue'), props: true, meta: { title: 'Security event' } },
        { path: 'statistics', component: () => import('@/views/monitoring/StatisticsView.vue'), meta: { title: 'Statistics' } },
        { path: 'uptime', component: () => import('@/views/monitoring/UptimeView.vue'), meta: { title: 'Uptime' } },
        { path: 'alerts', component: () => import('@/views/monitoring/AlertsView.vue'), meta: { title: 'Alerts' } },
        { path: 'logs', component: () => import('@/views/monitoring/LogsView.vue'), meta: { title: 'Logs' } },
        { path: 'network-tools', component: () => import('@/views/tools/NetworkToolsView.vue'), meta: { title: 'Network Tools' } },
        { path: 'interfaces', component: () => import('@/views/tools/InterfacesView.vue'), meta: { title: 'Interfaces' } },
        { path: 'web-server', component: () => import('@/views/tools/WebServerView.vue'), meta: { title: 'Static Web Server' } },
        { path: 'plugins', component: () => import('@/views/extensions/PluginsView.vue'), meta: { title: 'Plugins' } },
        { path: 'plugins/:id', component: () => import('@/views/extensions/PluginView.vue'), meta: { title: 'Plugin' } },
        { path: 'app-store', component: () => import('@/views/extensions/AppStoreView.vue'), meta: { title: 'App Store' } },
        { path: 'mcp', component: () => import('@/views/extensions/McpView.vue'), meta: { title: 'MCP' } },
        { path: 'domain-api', component: () => import('@/views/extensions/DomainApiView.vue'), meta: { title: 'Domain API' } },
        { path: 'ai-analysis', component: () => import('@/views/settings/AiAnalysisView.vue'), meta: { title: 'AI Analysis' } },
        { path: 'error-pages', component: () => import('@/views/settings/ErrorPagesView.vue'), meta: { title: 'Error Pages' } },
        { path: 'utilities/:tab?', component: () => import('@/views/settings/UtilitiesView.vue'), meta: { title: 'Utilities' } },
        { path: 'quick-start', component: () => import('@/views/QuickStartView.vue'), meta: { title: 'Quick Start' } },
      ],
    },
    { path: '/:path(.*)*', redirect: '/' },
  ],
})

router.beforeEach(async (to) => {
  // An unreachable server counts as logged out, the login page shows what is wrong
  const loggedIn = await useSessionStore().check().catch(() => false)
  if (to.meta.public) return loggedIn ? '/' : true
  return loggedIn || { name: 'login', query: to.fullPath === '/' ? {} : { redirect: to.fullPath } }
})

router.afterEach((to) => {
  document.title = to.meta.title ? `${to.meta.title} | Connector` : 'Connector'
})

setUnauthorizedHandler(() => {
  const session = useSessionStore()
  if (!session.authenticated) return
  session.clear()
  router.push({ name: 'login', query: { redirect: router.currentRoute.value.fullPath } })
})
