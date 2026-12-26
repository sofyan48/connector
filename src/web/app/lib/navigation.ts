import type { Component } from 'vue'
import {
  BadgeCheckIcon,
  BellIcon,
  BlocksIcon,
  BotIcon,
  ChartColumnIcon,
  CirclePlusIcon,
  CornerUpRightIcon,
  FileKeyIcon,
  FileWarningIcon,
  FolderTreeIcon,
  GlobeIcon,
  HeartPulseIcon,
  HouseIcon,
  LayoutDashboardIcon,
  ListIcon,
  LogInIcon,
  NetworkIcon,
  RefreshCwIcon,
  RocketIcon,
  ScanEyeIcon,
  ScrollTextIcon,
  ServerIcon,
  ShieldBanIcon,
  ShieldCheckIcon,
  StoreIcon,
  TerminalIcon,
  UserKeyIcon,
  WaypointsIcon,
  WebhookIcon,
  WrenchIcon,
} from '@lucide/vue'

export interface NavItem {
  title: string
  icon: Component
  /** Route of the page */
  to: string
}

export interface NavGroup {
  title?: string
  items: NavItem[]
}

export const navigation: NavGroup[] = [
  {
    items: [
      { title: 'Dashboard', icon: LayoutDashboardIcon, to: '/' },
      { title: 'Quick Start', icon: RocketIcon, to: '/quick-start' },
    ],
  },
  {
    title: 'Gateway',
    items: [
      { title: 'Ingress', icon: LogInIcon, to: '/ingress' },
      { title: 'Default Site', icon: HouseIcon, to: '/default-site' },
    ],
  },
  {
    title: 'Proxy',
    items: [
      { title: 'Hosts', icon: GlobeIcon, to: '/hosts' },
      { title: 'New Proxy Rule', icon: CirclePlusIcon, to: '/hosts/new' },
      { title: 'Virtual Directory', icon: FolderTreeIcon, to: '/virtual-directories' },
      { title: 'Stream Proxy', icon: WaypointsIcon, to: '/streams' },
      { title: 'Redirection', icon: CornerUpRightIcon, to: '/redirections' },
    ],
  },
  {
    title: 'Certificates',
    items: [
      { title: 'TLS / SSL', icon: BadgeCheckIcon, to: '/certificates' },
      { title: 'ACME', icon: RefreshCwIcon, to: '/acme' },
      { title: 'mTLS', icon: FileKeyIcon, to: '/mtls' },
    ],
  },
  {
    title: 'Security',
    items: [
      { title: 'Access Control', icon: ShieldBanIcon, to: '/access' },
      { title: 'Trusted Proxy', icon: ShieldCheckIcon, to: '/trusted-proxies' },
      { title: 'SSO / OAuth2', icon: UserKeyIcon, to: '/sso' },
      { title: 'Scan Protection', icon: ScanEyeIcon, to: '/scan-protection' },
      { title: 'Security Events', icon: ListIcon, to: '/security-events' },
    ],
  },
  {
    title: 'Monitoring',
    items: [
      { title: 'Statistics', icon: ChartColumnIcon, to: '/statistics' },
      { title: 'Uptime', icon: HeartPulseIcon, to: '/uptime' },
      { title: 'Alerts', icon: BellIcon, to: '/alerts' },
      { title: 'Logs', icon: ScrollTextIcon, to: '/logs' },
    ],
  },
  {
    title: 'Tools',
    items: [
      { title: 'Network Tools', icon: TerminalIcon, to: '/network-tools' },
      { title: 'Interfaces', icon: NetworkIcon, to: '/interfaces' },
      { title: 'Static Web Server', icon: ServerIcon, to: '/web-server' },
    ],
  },
  {
    title: 'Extensions',
    items: [
      { title: 'Plugins', icon: BlocksIcon, to: '/plugins' },
      { title: 'App Store', icon: StoreIcon, to: '/app-store' },
      { title: 'MCP', icon: BotIcon, to: '/mcp' },
      { title: 'Domain API', icon: WebhookIcon, to: '/domain-api' },
    ],
  },
  {
    title: 'Settings',
    items: [
      { title: 'Error Pages', icon: FileWarningIcon, to: '/error-pages' },
      { title: 'Utilities', icon: WrenchIcon, to: '/utilities' },
    ],
  },
]
