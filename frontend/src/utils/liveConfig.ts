import { apiCall } from '@/bridge/http'
import { DefaultRouteRule } from '@/constant/profile'

export type LiveNode = { tag: string; server: string; port: number; sni: string; password?: string }
export type LiveRule = { domain: string; outbound: string }
export type LiveConfig = {
  revision: string
  nodes: LiveNode[]
  rules: LiveRule[]
  running: boolean
  current: string
  fallback: string[]
  openai: string[]
  china: string[]
  ruleSets?: { tag: string; type: string; format: string }[]
  health?: Record<string, 'up' | 'down' | 'unknown'>
  traffic?: { upload: number; download: number; connections: number }
}

export async function liveConfig(edit?: Pick<LiveConfig, 'revision' | 'nodes' | 'rules'>) {
  const response = await apiCall<{ flag: boolean; data: LiveConfig | string }>(
    edit ? '/hotspot/save' : '/hotspot/state', ...(edit ? [edit] : []),
  )
  if (!response.flag || typeof response.data === 'string') throw new Error(String(response.data))
  return response.data
}

export const liveProxySource = {
  async load() {
    const snapshot = await liveConfig()
    return {
      snapshot,
      proxies: snapshot.nodes.map(n => ({
        type: 'trojan',
        tag: n.tag,
        server: n.server,
        server_port: n.port,
        password: '',
        tls: { enabled: true, server_name: n.sni },
      })),
    }
  },
  async save(snapshot: LiveConfig, proxies: unknown[]) {
    const nodes = proxies.map(parseProxy)
    await liveConfig({ revision: snapshot.revision, nodes, rules: snapshot.rules })
  },
}

function assertFields(value: unknown, fields: string[]): Record<string, unknown> {
  if (value == null || typeof value !== 'object' || Array.isArray(value) ||
      Object.keys(value).some(key => !fields.includes(key))) {
    throw new Error('Unsupported fields in this active configuration')
  }
  return value as Record<string, unknown>
}

export function parseProxy(value: unknown): LiveNode {
  const { type, tag, server, server_port, password, tls } = assertFields(value,
    ['type', 'tag', 'server', 'server_port', 'password', 'tls'])
  const { enabled, server_name } = assertFields(tls, ['enabled', 'server_name'])
  if (type !== 'trojan' || typeof tag !== 'string' || typeof server !== 'string' ||
      typeof server_port !== 'number' || !Number.isInteger(server_port) ||
      (password !== undefined && typeof password !== 'string') ||
      enabled !== true || typeof server_name !== 'string') {
    throw new Error('A Trojan node requires a tag, server, port and enabled TLS with a server name')
  }
  return { tag, server: server.trim(), port: server_port, sni: server_name.trim().toLowerCase(), password }
}

export function toLiveRules(rules: LiveRule[]) {
  return rules.map(({ domain, outbound }) => {
    const rule = DefaultRouteRule()
    rule.domain_suffix = [domain]
    rule.action_options.outbound = outbound
    return rule
  })
}

export function parseLiveRules(rules: IRule[]): LiveRule[] {
  return rules.flatMap(rule => {
    if (rule.domain_suffix.length < 1 || !rule.action_options.outbound) {
      throw new Error('A domain suffix and outbound are required')
    }
    return rule.domain_suffix.map(domain => ({
      domain: domain.trim().replace(/^\./, '').toLowerCase(),
      outbound: rule.action_options.outbound,
    }))
  })
}

export function compatibleNodes(content: string, snapshot: LiveConfig) {
  const values: unknown = JSON.parse(content)
  if (!Array.isArray(values)) throw new Error('Subscription content must be a node list')
  const tags = new Set(snapshot.nodes.map(n => n.tag))
  const candidates: LiveNode[] = []
  let skipped = 0
  for (const raw of values) {
    try {
      const node = parseProxy(raw)
      if (!/^[a-z][a-z0-9-]{0,31}$/.test(node.tag) || tags.has(node.tag) ||
          !node.password || !node.sni || !node.server || !/^[0-9a-fA-F:.]+$/.test(node.server) || node.port < 1 || node.port > 65535)
        throw new Error('Incompatible or conflicting node')
      tags.add(node.tag)
      candidates.push(node)
    } catch { skipped++ }
  }
  return { candidates, skipped, slots: Math.max(0, 10 - snapshot.nodes.length) }
}

export function compatibleRuleSuffixes(content: string, snapshot: LiveConfig) {
  const source: unknown = JSON.parse(content)
  if (!source || typeof source !== 'object' || !Array.isArray((source as {rules?: unknown}).rules))
    throw new Error('Only JSON source rule sets are supported')
  const rules = (source as {rules: unknown[]}).rules
  const existing = new Set(snapshot.rules.map(r => r.domain))
  const fixed = snapshot.openai
  const suffixes: string[] = []
  let skipped = 0
  for (const entry of rules) {
    if (!entry || typeof entry !== 'object' || Object.keys(entry).length !== 1) {
      skipped++
      continue
    }
    const value = (entry as {domain_suffix?: unknown}).domain_suffix
    const values = typeof value === 'string' ? [value] : value
    if (!Array.isArray(values)) { skipped++; continue }
    for (const item of values) {
      const suffix = typeof item === 'string' ? item.trim().replace(/^\./, '').toLowerCase() : ''
      if (!/^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(suffix) || existing.has(suffix) ||
          fixed.some(f => suffix === f || suffix.endsWith('.' + f))) {
        skipped++
        continue
      }
      existing.add(suffix)
      suffixes.push(suffix)
    }
  }
  return { candidates: suffixes, skipped, slots: Math.max(0, 48 - snapshot.rules.length) }
}
