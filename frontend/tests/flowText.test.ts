import { describe, expect, it } from 'vitest'
import { defaultFlowConfig, finishSteps, flowBranchOf, flowInitError } from '../src/features/gitflow/flowText'
import type { FlowConfig } from '../src/api/types'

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
