import { describe, expect, it } from 'vitest'
import { ageText, countsSummary, formatBytes, gcCancelledText, gcConfirmText, lostObjectsView, processLabel, recoverName, reflogKey, reflogPage, reflogReloadLimit, reflogKind, isCancelledMessage, isGitBusyMessage, killConfirmFor, killConfirmText } from '../src/features/maintenance/maintenanceText'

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

describe('reflogKind', () => {
  it('takes the word before the first colon or parenthesis', () => {
    const cases: [string, string][] = [
      ['commit: x', 'commit'], ['commit (amend): x', 'commit'], ['commit (initial): x', 'commit'],
      ['checkout: moving from a to b', 'checkout'], ['reset: moving to HEAD~1', 'reset'],
      ['merge feat: Fast-forward', 'merge'], ['rebase -i (finish): returning to refs/heads/main', 'rebase'],
      ['rebase -i (start): checkout abc', 'rebase'], ['pull: Fast-forward', 'pull'], ['cherry-pick: x', 'cherry-pick'],
      ['branch: Created from HEAD', 'branch'], ['stash: x', 'other'], ['', 'other'],
    ]
    for (const [action, kind] of cases) expect(reflogKind(action), action).toBe(kind)
  })
})

describe('lostObjectsView', () => {
  const list = [
    { hash: 'a', type: 'commit', date: 1, author: '', subject: '' },
    { hash: 'b', type: 'blob', date: 0, author: '', subject: '' },
    { hash: 'c', type: 'tree', date: 0, author: '', subject: '' },
    { hash: 'd', type: 'tag', date: 0, author: '', subject: '' },
  ] as const
  it('hides blobs and trees unless showAll, keeping the order', () => {
    expect(lostObjectsView([...list], false).map(o => o.hash)).toEqual(['a', 'd'])
    expect(lostObjectsView([...list], true).map(o => o.hash)).toEqual(['a', 'b', 'c', 'd'])
  })
})

describe('recoverName', () => {
  it('uses the first 7 characters of the hash', () => {
    expect(recoverName({ hash: 'abcdef0123', type: 'commit', date: 0, author: '', subject: '' })).toBe('recovered-abcdef0')
  })
})

describe('reflogReloadLimit', () => {
  it('keeps the loaded pages, between one page and the backend cap', () => {
    expect(reflogReloadLimit(0, 500)).toBe(500)
    expect(reflogReloadLimit(120, 500)).toBe(500)
    expect(reflogReloadLimit(1000, 500)).toBe(1000)
    expect(reflogReloadLimit(1500, 500)).toBe(1000)
  })
})

describe('reflogKey', () => {
  const e = { selector: 'HEAD@{0}', hash: 'abc', shortHash: 'abc', action: 'commit: x', time: 5, subject: 's' }
  it('ignores the position, so a prepended entry keeps the selection', () => {
    expect(reflogKey({ ...e, selector: 'HEAD@{3}' })).toBe(reflogKey(e))
  })
  it('differs by hash, time, action or subject', () => {
    expect(reflogKey({ ...e, action: 'reset: moving to HEAD~1' })).not.toBe(reflogKey(e))
    expect(reflogKey({ ...e, hash: 'abd' })).not.toBe(reflogKey(e))
    expect(reflogKey({ ...e, time: 6 })).not.toBe(reflogKey(e))
    expect(reflogKey({ ...e, subject: 't' })).not.toBe(reflogKey(e))
  })
})

describe('reflogPage', () => {
  it('has more only when the extra entry came back', () => {
    expect(reflogPage([1, 2, 3], 2)).toEqual({ entries: [1, 2], more: true })
    expect(reflogPage([1, 2], 2)).toEqual({ entries: [1, 2], more: false })
    expect(reflogPage([], 2)).toEqual({ entries: [], more: false })
  })
})

describe('isCancelledMessage', () => {
  it('matches the backend cancel text', () => {
    expect(isCancelledMessage('operation cancelled')).toBe(true)
    expect(isCancelledMessage('git gc: operation cancelled by the user')).toBe(true)
  })
  it('does not match other errors', () => {
    expect(isCancelledMessage('')).toBe(false)
    expect(isCancelledMessage('fatal: not a git repository')).toBe(false)
    expect(isCancelledMessage('Operation Cancelled')).toBe(false)
  })
})

describe('killConfirmFor', () => {
  it('lists the redacted command lines', () => {
    const t = killConfirmFor([{ args: ['fetch', 'https://***@h/x'] }, { args: ['gc'] }])
    expect(t.startsWith(killConfirmText)).toBe(true)
    expect(t).toContain('git fetch https://***@h/x\ngit gc')
  })
  it('caps the list', () => {
    const t = killConfirmFor(Array.from({ length: 12 }, (_, i) => ({ args: ['x' + i] })), 10)
    expect(t).toContain('git x9')
    expect(t).not.toContain('git x10')
    expect(t).toContain('… and 2 more')
  })
  it('is the plain text without processes', () => { expect(killConfirmFor([])).toBe(killConfirmText) })
})

describe('isGitBusyMessage', () => {
  it('only matches the still-running error', () => {
    expect(isGitBusyMessage('a git command started by the app is still running: git fetch')).toBe(true)
    expect(isGitBusyMessage('index.lock is not a regular file')).toBe(false)
  })
})
