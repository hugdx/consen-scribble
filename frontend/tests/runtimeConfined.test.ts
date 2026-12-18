import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const SRC = fileURLToPath(new URL('../src', import.meta.url))
const ALLOWED = new Set(['api/index.ts', 'main.tsx'])
const RUNTIME_USE = /wailsjs|@wailsio\/runtime|window as any\)\?\.(go|runtime)/

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((d) => {
    const p = join(dir, d.name)
    if (d.isDirectory()) return sources(p)
    return /\.(ts|tsx)$/.test(d.name) ? [p] : []
  })
}

describe('Wails runtime seam', () => {
  it('only the api adapter touches the Wails runtime', () => {
    const offenders = sources(SRC)
      .map((p) => relative(SRC, p).split('\\').join('/'))
      .filter((rel) => !ALLOWED.has(rel))
      .filter((rel) => RUNTIME_USE.test(readFileSync(join(SRC, rel), 'utf8')))
    expect(offenders).toEqual([])
  })
})
