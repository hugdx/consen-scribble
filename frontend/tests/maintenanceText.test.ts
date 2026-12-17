import { describe, expect, it } from 'vitest'
import { ageText, countsSummary, formatBytes, gcCancelledText, gcConfirmText, processLabel } from '../src/features/maintenance/maintenanceText'

describe('formatBytes', () => {
  it('uses binary units with one decimal above bytes', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(1536)).toBe('1.5 KiB')
    expect(formatBytes(2097152)).toBe('2.0 MiB')
    expect(formatBytes(3758096384)).toBe('3.5 GiB')
  })
})

describe('ageText', () => {
  const now = 1_000_000_000_000
  const ago = (s: number) => ageText(now / 1000 - s, now)
  it('words the age', () => {
    expect(ago(0)).toBe('just now')
    expect(ago(59)).toBe('just now')
    expect(ago(60)).toBe('1 minute ago')
    expect(ago(300)).toBe('5 minutes ago')
    expect(ago(2 * 3600)).toBe('2 hours ago')
    expect(ago(3 * 86400)).toBe('3 days ago')
  })
  it('treats a time in the future as just now', () => expect(ago(-30)).toBe('just now'))
})

describe('gcConfirmText', () => {
  it('asks only for prune now', () => {
    const t = gcConfirmText('now')!
    expect(t).toContain('immediately')
    expect(t).toContain('Recover lost objects')
    expect(gcConfirmText('')).toBeNull()
    expect(gcConfirmText('never')).toBeNull()
  })
})

describe('gcCancelledText', () => {
  it('is the ruling R12 text', () => {
    expect(gcCancelledText).toBe("Compress database was stopped. Temporary pack files are removed by the next gc. If a git command now reports that a '.lock' file exists, make sure no git program is running and delete that file.")
  })
})

describe('processLabel', () => {
  const p = (args: string[]) => ({ id: 1, pid: 2, dir: '/r', args, opId: '', started: 0 })
  it('joins the args after git', () => expect(processLabel(p(['fetch', 'origin']))).toBe('git fetch origin'))
  it('cuts long labels with an ellipsis', () => {
    const s = processLabel(p(['x'.repeat(300)]))
    expect(s).toHaveLength(120)
    expect(s.endsWith('…')).toBe(true)
  })
  it('honours max', () => expect(processLabel(p(['fetch', 'origin']), 8)).toBe('git fet…'))
})

describe('countsSummary', () => {
  it('summarises loose and packed objects', () => {
    const c = { loose: 3, looseSize: 2048, inPack: 9, packs: 1, packSize: 1048576, garbage: 0, garbageSize: 0 }
    expect(countsSummary(c)).toBe('3 loose (2.0 KiB), 1 packs (1.0 MiB)')
  })
})
