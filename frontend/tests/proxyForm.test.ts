import { describe, expect, it } from 'vitest'
import { buildProxyUrl, maskProxyPassword, parseProxyUrl } from '../src/features/settings/proxyForm'

const base = { scheme: 'http', host: 'proxy.local', port: '3128', user: '' } as const

describe('buildProxyUrl', () => {
  it('builds scheme://host:port', () => expect(buildProxyUrl(base)).toEqual({ url: 'http://proxy.local:3128' }))
  it('encodes the user', () =>
    expect(buildProxyUrl({ ...base, user: 'a b@c' })).toEqual({ url: 'http://a%20b%40c@proxy.local:3128' }))
  it('the port is optional', () => expect(buildProxyUrl({ ...base, port: '' })).toEqual({ url: 'http://proxy.local' }))
  it('rejects a port out of range', () => {
    for (const port of ['70000', '0', 'abc', '12.5']) expect(buildProxyUrl({ ...base, port })).toEqual({ error: 'Port must be 1–65535' })
  })
  it('rejects a host with a scheme, path, @ or space', () => {
    const e = { error: 'Enter a host name or address, without a scheme or path' }
    for (const host of ['http://x', 'a/b', 'u@h', 'a b', '']) expect(buildProxyUrl({ ...base, host })).toEqual(e)
  })
  it('explains a bare IPv6 address', () =>
    expect(buildProxyUrl({ ...base, host: '::1' })).toEqual({ error: 'Put IPv6 addresses in brackets: [::1]' }))
  it('accepts a bracketed IPv6 host', () => expect(buildProxyUrl({ ...base, host: '[::1]' })).toEqual({ url: 'http://[::1]:3128' }))
})

describe('parseProxyUrl', () => {
  it('parses a full url', () =>
    expect(parseProxyUrl('socks5h://u@h:1080')).toEqual({ scheme: 'socks5h', host: 'h', port: '1080', user: 'u' }))
  it('defaults the scheme to http', () => expect(parseProxyUrl('h:8080')).toEqual({ scheme: 'http', host: 'h', port: '8080', user: '' }))
  it('decodes the user', () => expect(parseProxyUrl('http://a%20b%40c@h')?.user).toBe('a b@c'))
  it('rejects garbage', () => { for (const s of ['::bad', '', 'socks4://h', 'http://u:p@h', 'h:99999']) expect(parseProxyUrl(s)).toBeNull() })
  it('round-trips', () => {
    const f = { scheme: 'https', host: 'p.example', port: '443', user: 'me@x' } as const
    expect(parseProxyUrl((buildProxyUrl(f) as { url: string }).url)).toEqual(f)
  })
})

describe('maskProxyPassword', () => {
  it('hides a password', () => expect(maskProxyPassword('fatal: http://u:secret@h:1 failed')).toBe('fatal: http://u:***@h:1 failed'))
  it('masks without a scheme', () => expect(maskProxyPassword('u:secret@proxy:8080')).toBe('u:***@proxy:8080'))
  it('masks a password with a slash', () => expect(maskProxyPassword('http://u:a/b@h:1')).toBe('http://u:***@h:1'))
  it('masks a password with an @', () => expect(maskProxyPassword('http://u:p@ss@h:1')).toBe('http://u:***@h:1'))
  it('leaves values without credentials alone', () => {
    for (const v of ['h:8080', 'http://h:8080', 'socks5h://u@h:1080', 'fatal: bad value', '']) expect(maskProxyPassword(v)).toBe(v)
  })
  it('leaves other text alone', () => expect(maskProxyPassword('http://u@h')).toBe('http://u@h'))
})
