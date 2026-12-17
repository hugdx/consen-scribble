import { describe, expect, it } from 'vitest'
import { defaultFlowConfig, finishOutcome, finishSteps, flowBranchOf, flowInitError } from '../src/features/gitflow/flowText'
import type { FlowConfig, OpResult } from '../src/api/types'

const cfg: FlowConfig = {
  initialized: true, master: 'main', develop: 'develop',
  feature: 'feature/', release: 'release/', hotfix: 'hotfix/', support: 'support/', versionTag: 'v',
}

describe('flowBranchOf', () => {
  it('splits a branch into kind and name', () => {
    expect(flowBranchOf('feature/a/b', cfg)).toEqual({ kind: 'feature', name: 'a/b' })
    expect(flowBranchOf('release/1.0', cfg)).toEqual({ kind: 'release', name: '1.0' })
    expect(flowBranchOf('hotfix/x', cfg)).toEqual({ kind: 'hotfix', name: 'x' })
  })
  it('returns null for other branches', () => {
    expect(flowBranchOf('develop', cfg)).toBeNull()
    expect(flowBranchOf('featurex', cfg)).toBeNull()
    expect(flowBranchOf('feature/', cfg)).toBeNull()
  })
})

describe('defaultFlowConfig', () => {
  it('prefers main over master', () => {
    expect(defaultFlowConfig(['master']).master).toBe('master')
    expect(defaultFlowConfig(['main', 'master']).master).toBe('main')
    const d = defaultFlowConfig([])
    expect([d.develop, d.feature, d.release, d.hotfix, d.support, d.versionTag]).toEqual(['develop', 'feature/', 'release/', 'hotfix/', 'support/', ''])
  })
})

describe('flowInitError', () => {
  it('accepts a valid configuration', () => { expect(flowInitError(cfg)).toBe('') })
  it('rejects equal master and develop', () => {
    expect(flowInitError({ ...cfg, develop: 'main' })).toBe('master and develop must be different branches')
  })
  it('rejects empty or duplicate prefixes', () => {
    expect(flowInitError({ ...cfg, hotfix: '' })).toBe('prefixes must be non-empty and different')
    expect(flowInitError({ ...cfg, hotfix: 'release/' })).toBe('prefixes must be non-empty and different')
  })
  it('rejects empty branch names', () => {
    expect(flowInitError({ ...cfg, master: ' ' })).not.toBe('')
  })
})

describe('finishSteps', () => {
  const off = { tagMessage: '', noTag: false, keepBranch: false }
  it('lists the release steps', () => {
    expect(finishSteps('release', '1.0', cfg, off)).toEqual(['Merge release/1.0 into main', 'Tag v1.0', 'Merge main into develop', 'Delete release/1.0'])
  })
  it('drops the tag line with noTag', () => {
    expect(finishSteps('hotfix', 'x', cfg, { ...off, noTag: true })).toEqual(['Merge hotfix/x into main', 'Merge main into develop', 'Delete hotfix/x'])
  })
  it('keeps a feature branch', () => {
    expect(finishSteps('feature', 'x', cfg, { ...off, keepBranch: true })).toEqual(['Merge feature/x into develop'])
  })
})

describe('finishOutcome', () => {
  const res = (p: Partial<OpResult>): OpResult => ({ success: false, inProgress: false, conflicts: [], output: '', ...p } as OpResult)
  it('appends the step output on success', () => {
    const o = finishOutcome(res({ success: true, output: 'Merged a into b' }), 'feature/a')
    expect(o.kind).toBe('ok')
    expect(o.text).toBe('Finish feature/a completed\nMerged a into b')
  })
  it('keeps the merge output and the run-again hint on a conflict', () => {
    const o = finishOutcome(res({ inProgress: true, conflicts: ['x.txt'], output: 'CONFLICT (content): x.txt' }), 'feature/a')
    expect(o.kind).toBe('conflicts')
    expect(o.text).toContain('CONFLICT (content): x.txt')
    expect(o.text.endsWith('After committing the merge, run Finish again.')).toBe(true)
  })
  it('does not repeat the output of a failed merge', () => {
    const o = finishOutcome(res({ output: 'boom' }), 'feature/a')
    expect(o.kind).toBe('failed')
    expect(o.text.match(/boom/g)).toHaveLength(1)
  })
  it('does not tell a plain failure to run Finish again', () => {
    expect(finishOutcome(res({ output: 'boom' }), 'feature/a').text).not.toContain('run Finish again')
  })
  it('tells a stopped merge to run Finish again', () => {
    const o = finishOutcome(res({ inProgress: true, output: 'paused' }), 'feature/a')
    expect(o.kind).toBe('stopped')
    expect(o.text.endsWith('After committing the merge, run Finish again.')).toBe(true)
  })
})
