const DDNS_PROVIDER_LABELS: Record<string, string> = {
  cloudflare: 'Cloudflare',
  dnspod: 'DNSPod',
  esa: '阿里云 ESA 源站同步',
  edgeone: '腾讯云 EdgeOne 源站同步',
  alidns: '阿里云 DNS',
  tencentcloud: '腾讯云 DNS',
  volcengine: '火山引擎 DNS',
  huaweicloud: '华为云 DNS',
  baiducloud: '百度云 DNS',
  dnshe: 'DNSHE',
}

export function ddnsProviderLabel(provider: string): string {
  const key = provider.trim().toLowerCase()
  return DDNS_PROVIDER_LABELS[key] ?? provider
}
