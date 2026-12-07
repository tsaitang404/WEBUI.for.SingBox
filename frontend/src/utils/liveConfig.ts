import { apiCall } from '@/bridge/http'
import { DefaultRouteRule } from '@/constant/profile'

type Node = { tag: string; server: string; port: number; sni: string; password?: string }
type Rule = { domain: string; outbound: string }
export type LiveConfig = {
  revision: string
  nodes: Node[]
  rules: Rule[]
  running: boolean
  current: string
  fallback: string[]
  openai: string[]
  china: string[]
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

export function parseProxy(value: unknown): Node {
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

export function toLiveRules(rules: Rule[]) {
  return rules.map(({ domain, outbound }) => {
    const rule = DefaultRouteRule()
    rule.domain_suffix = [domain]
    rule.action_options.outbound = outbound
    return rule
  })
}

export function parseLiveRules(rules: IRule[]): Rule[] {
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
