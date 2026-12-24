import { describe, expect, it, vi } from 'vitest'
vi.mock('@/bridge/http',()=>({ apiCall:vi.fn() }))
vi.mock('@/constant/profile',()=>({ DefaultRouteRule:vi.fn() }))
import { compatibleNodes, compatibleRuleSuffixes, type LiveConfig } from '@/utils/liveConfig'
const snapshot: LiveConfig = {
  revision:'r', nodes:[{tag:'silk',server:'1.1.1.1',port:443,sni:'example.org'},{tag:'soul',server:'9.9.9.9',port:443,sni:'example.net'}],
  rules:[{domain:'existing.example',outbound:'direct'}], running:true, current:'silk',
  openai:['openai.com','chatgpt.com'],china:['geoip-cn'],fallback:['silk','soul','direct'],
}
const node = (tag:string) => ({type:'trojan',tag,server:'8.8.8.8',server_port:443,password:'test-only',tls:{enabled:true,server_name:'example.org'}})
describe('managed library imports',()=>{
  it('only stages compatible nodes and never overwrites live tags',()=>{
    const r=compatibleNodes(JSON.stringify([node('new-node'),node('silk'),node('new-node'),{...node('unsafe'),tls:{enabled:true,server_name:'example.org',insecure:true}},{...node('bad'),type:'vless'}]),snapshot)
    expect(r.candidates.map(n=>n.tag)).toEqual(['new-node'])
    expect(r.skipped).toBe(4)
    expect(r.slots).toBe(8)
    expect(snapshot.nodes.map(n=>n.tag)).toEqual(['silk','soul'])
  })
  it('rejects imports that broaden a combined rule, conflict with fixed policy, or overwrite existing rules',()=>{
    const r=compatibleRuleSuffixes(JSON.stringify({version:2,rules:[{domain_suffix:['new.example','existing.example','api.openai.com','new.example']},{domain_suffix:['not-alone.example'],ip_cidr:['1.1.1.1/32']},{ip_cidr:['8.8.8.8/32']}]}),snapshot)
    expect(r.candidates).toEqual(['new.example'])
    expect(r.skipped).toBe(5)
    expect(r.slots).toBe(47)
    expect(snapshot.rules).toHaveLength(1)
  })
})
