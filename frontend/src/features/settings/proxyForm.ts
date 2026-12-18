export interface ProxyForm { scheme: 'http' | 'https' | 'socks5' | 'socks5h'; host: string; port: string; user: string }

export const PROXY_SCHEMES: ProxyForm['scheme'][] = ['http', 'https', 'socks5', 'socks5h']

const HOST_ERROR = 'Enter a host name or address, without a scheme or path'
const IPV6_ERROR = 'Put IPv6 addresses in brackets: [::1]'
const PORT_ERROR = 'Port must be 1–65535'

const validHost = (h: string) => h !== '' && (/^\[[0-9A-Fa-f:.]+\]$/.test(h) || !/[\s/\\@:?#[\]]/.test(h))
const validPort = (p: string) => /^\d{1,5}$/.test(p) && +p >= 1 && +p <= 65535

/** `<scheme>://[<user>@]<host>[:<port>]`; the user is percent-encoded. */
export function buildProxyUrl(f: ProxyForm): { url: string } | { error: string } {
  const host = f.host.trim()
  const port = f.port.trim()
  const user = f.user.trim()
  if (/^[0-9A-Fa-f:.]*:[0-9A-Fa-f:.]*:[0-9A-Fa-f:.]*$/.test(host)) return { error: IPV6_ERROR }
  if (!validHost(host)) return { error: HOST_ERROR }
  if (port !== '' && !validPort(port)) return { error: PORT_ERROR }
  return { url: `${f.scheme}://${user ? `${encodeURIComponent(user)}@` : ''}${host}${port ? `:${port}` : ''}` }
}

/** Fills the form from an existing http.proxy value; null when it is not of the form this page writes. */
export function parseProxyUrl(s: string): ProxyForm | null {
  const m = /^(?:(http|https|socks5|socks5h):\/\/)?(?:([^@/:]*)@)?(\[[0-9A-Fa-f:.]+\]|[^\s/\\@:?#[\]]+)(?::(\d+))?\/?$/i.exec(s.trim())
  if (!m) return null
  if (m[4] !== undefined && !validPort(m[4])) return null
  let user = ''
  try { user = decodeURIComponent(m[2] ?? '') } catch { return null }
  return { scheme: (m[1] ?? 'http').toLowerCase() as ProxyForm['scheme'], host: m[3], port: m[4] ?? '', user }
}

/**
 * Hides the password of `scheme://user:password@host` (the scheme may be missing) wherever it occurs in a text.
 * The password runs to the LAST `@` of its word, so a `/` or `@` inside it does not leak a part.
 */
export function maskProxyPassword(text: string): string {
  if (text.includes('//')) return text.replace(/(\/\/[^:@/\s]*):\S*@/g, '$1:***@')
  return text.replace(/^([^:@/\s]*):\S*@/, '$1:***@')
}
