import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { devCsp, prodCsp } from '../src/csp'

const directives = (p: string) =>
  new Map(p.split(';').map(d => d.trim().split(/\s+/)).map(([k, ...v]) => [k, v]))

describe('CSP', () => {
  it('production allows scripts only from the app, no inline or eval', () => {
    const d = directives(prodCsp)
    for (const k of ['default-src', 'script-src', 'connect-src', 'worker-src']) {
      const v = d.get(k) ?? []
      expect(v, k).toContain("'self'")
      for (const bad of ["'unsafe-inline'", "'unsafe-eval'", '*', 'http:', 'https:', 'data:', 'blob:'])
        expect(v, k).not.toContain(bad)
    }
    expect(d.get('object-src')).toEqual(["'none'"])
    expect(d.get('base-uri')).toEqual(["'none'"])
    expect(d.get('img-src')).toEqual(["'self'", 'wails:', 'data:', 'blob:'])
  })

  it('dev only allows local images', () => {
    expect(devCsp).toBe("img-src 'self' data: blob:")
  })

  it('index.html has no hand-written policy (the plugin injects it)', () => {
    const html = readFileSync(new URL('../index.html', import.meta.url), 'utf8')
    expect(html).not.toContain('Content-Security-Policy')
  })
})
