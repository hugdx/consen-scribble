import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

describe('index.html CSP', () => {
  it('only allows local images', () => {
    const html = readFileSync(new URL('../index.html', import.meta.url), 'utf8')
    expect(html).toContain("img-src 'self' data: blob:")
  })
})
