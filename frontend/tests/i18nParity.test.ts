import { describe, expect, it } from 'vitest'
import en from '../src/i18n/en.json'
import { bisectTitle, verdictLabel } from '../src/features/bisect/bisectText'
import { finishSteps } from '../src/features/gitflow/flowText'
import { promptTitle } from '../src/features/rebase/messagePrompt'
import { NO_SHELL_NOTE, SCRIPT_EVENTS, SCRIPT_VARIABLES, SHELL_WARNINGS } from '../src/features/scripts/scriptText'
import type { BisectInfo, FlowConfig, FlowKind, MessagePrompt } from '../src/api/types'

/** The component's closed sets are translated from en.json keys; these tests keep the English templates equal to the pure modules' text. */
const fill = (tpl: string, p: Record<string, string | number> = {}) => tpl.replace(/\{\{(\w+)\}\}/g, (_, k: string) => String(p[k]))

describe('scripts catalogue keys match scriptText', () => {
  it('shell warnings, in order', () => expect(Object.values(en.scripts.warn)).toEqual(SHELL_WARNINGS))
  it('no-shell note', () => expect(en.scripts.help.noShellNote).toBe(NO_SHELL_NOTE))
  it('events', () => {
    expect(Object.keys(en.scripts.events)).toEqual(SCRIPT_EVENTS.map(e => e.id))
    expect(Object.values(en.scripts.events)).toEqual(SCRIPT_EVENTS.map(e => e.label))
  })
  it('variables', () => {
    expect(Object.keys(en.scripts.vars)).toEqual(SCRIPT_VARIABLES.map(v => v.name))
    expect(Object.values(en.scripts.vars)).toEqual(SCRIPT_VARIABLES.map(v => v.help))
  })
})

const info = (x: Partial<BisectInfo>): BisectInfo => ({
  active: true, termBad: 'bad', termGood: 'good', firstParent: false, start: '', bad: '', good: [], skipped: [], current: '',
  remaining: -1, steps: -1, firstBad: '', candidates: [], log: '', ...x,
})

describe('bisect templates', () => {
  const T = en.bisect
  // Same branch order as BisectBanner.
  const title = (b: BisectInfo) => b.firstBad ? fill(T.title.firstBad, { term: b.termBad, hash: b.firstBad.slice(0, 10) })
    : b.candidates.length > 0 ? fill(T.title.onlySkipped, { n: b.candidates.length })
    : b.good.length === 0 && !b.bad ? fill(T.title.markBoth, { bad: b.termBad, good: b.termGood })
    : !b.bad ? fill(T.title.markBad, { bad: b.termBad })
    : b.good.length === 0 ? fill(T.title.markGood, { good: b.termGood })
    : b.remaining < 0 ? T.title.markCurrent
    : fill(T.title.remaining, { revisions: b.remaining, steps: b.steps })
  it('titles', () => {
    for (const b of [
      info({ firstBad: '0123456789abcdef', termBad: 'new' }), info({ candidates: ['a', 'b'] }), info({}),
      info({ bad: 'x', termGood: 'old' }), info({ good: ['y'], termBad: 'new' }), info({ bad: 'x', good: ['y'] }),
      info({ bad: 'x', good: ['y'], remaining: 7, steps: 3 }),
    ]) expect(title(b)).toBe(bisectTitle(b))
  })
  it('verdict labels', () => {
    const b = info({ termBad: 'new', termGood: 'old' })
    expect(fill(T.markAs, { term: b.termGood })).toBe(verdictLabel(b, 'good'))
    expect(fill(T.markAs, { term: b.termBad })).toBe(verdictLabel(b, 'bad'))
    expect(T.skip).toBe(verdictLabel(b, 'skip'))
  })
})

describe('rebase prompt templates', () => {
  const T = en.rebase.prompt
  const title = (p: MessagePrompt) => p.action === 'reword' ? fill(T.reword, { hash: p.hash.slice(0, 8) })
    : p.action === 'squash' || p.action === 'fixup' || p.comments.includes('This is a combination of') ? T.combine
    : T.edit
  it('titles', () => {
    const mk = (x: Partial<MessagePrompt>): MessagePrompt => ({ id: '1', action: '', hash: '', message: '', comments: '', ...x })
    for (const p of [mk({ action: 'reword', hash: '0123456789abcdef' }), mk({ action: 'fixup' }), mk({ action: 'squash' }),
      mk({ comments: '# This is a combination of 2 commits.' }), mk({ action: 'edit' })]) expect(title(p)).toBe(promptTitle(p))
  })
})

describe('git-flow finish step templates', () => {
  const T = en.gitflow.finish
  const cfg: FlowConfig = { initialized: true, master: 'main', develop: 'develop', feature: 'feature/', release: 'release/', hotfix: 'hotfix/', support: 'support/', versionTag: 'v' }
  // Same step order as FlowFinishDialog.
  const steps = (kind: FlowKind, name: string, noTag: boolean, keepBranch: boolean) => {
    const branch = cfg[kind] + name
    return [
      ...(kind === 'feature'
        ? [fill(T.stepMerge, { from: branch, into: cfg.develop })]
        : [fill(T.stepMerge, { from: branch, into: cfg.master }),
          ...(noTag ? [] : [fill(T.stepTag, { name: `${cfg.versionTag}${name}` })]),
          fill(T.stepMerge, { from: cfg.master, into: cfg.develop })]),
      ...(keepBranch ? [] : [fill(T.stepDelete, { branch })]),
    ]
  }
  it('steps', () => {
    for (const kind of ['feature', 'release', 'hotfix'] as FlowKind[]) for (const noTag of [false, true]) for (const keepBranch of [false, true]) {
      expect(steps(kind, 'x', noTag, keepBranch)).toEqual(finishSteps(kind, 'x', cfg, { tagMessage: '', noTag, keepBranch }))
    }
  })
})
