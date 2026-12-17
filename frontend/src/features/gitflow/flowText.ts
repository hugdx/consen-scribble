import type { FlowConfig, FlowFinishOptions, FlowKind, OpResult } from '../../api/types'
import { opOutcome, type OpOutcome } from '../branches/opOutcome'

const KINDS: FlowKind[] = ['feature', 'release', 'hotfix']

/** The prefix of a git-flow branch type. */
export const flowPrefix = (c: FlowConfig, kind: FlowKind): string => c[kind]

/** The git-flow type and name of a local branch, or null when it is not a feature / release / hotfix branch. */
export function flowBranchOf(branch: string, c: FlowConfig): { kind: FlowKind; name: string } | null {
  for (const kind of KINDS) {
    const p = c[kind]
    if (p !== '' && branch.startsWith(p) && branch.length > p.length) return { kind, name: branch.slice(p.length) }
  }
  return null
}

/** Settings of a fresh git-flow setup: main when the repository has it, else master. */
export function defaultFlowConfig(localBranches: string[]): FlowConfig {
  return {
    initialized: false, master: localBranches.includes('main') ? 'main' : 'master', develop: 'develop',
    feature: 'feature/', release: 'release/', hotfix: 'hotfix/', support: 'support/', versionTag: '',
  }
}

/** Why the settings cannot be stored (same rules as the backend's FlowInit, without branch existence), or ''. */
export function flowInitError(c: FlowConfig): string {
  if (c.master.trim() === '' || c.develop.trim() === '') return 'master and develop branch names are required'
  if (c.master === c.develop) return 'master and develop must be different branches'
  const prefixes = [c.feature, c.release, c.hotfix, c.support]
  if (prefixes.some(p => p === '') || new Set(prefixes).size !== prefixes.length) return 'prefixes must be non-empty and different'
  return ''
}

/** The steps a Finish performs, for the confirmation list. */
export function finishSteps(kind: FlowKind, name: string, c: FlowConfig, o: FlowFinishOptions): string[] {
  const branch = flowPrefix(c, kind) + name
  const steps: string[] = []
  if (kind === 'feature') {
    steps.push(`Merge ${branch} into ${c.develop}`)
  } else {
    steps.push(`Merge ${branch} into ${c.master}`)
    if (!o.noTag) steps.push(`Tag ${c.versionTag}${name}`)
    steps.push(`Merge ${c.master} into ${c.develop}`)
  }
  if (!o.keepBranch) steps.push(`Delete ${branch}`)
  return steps
}

export const FINISH_AGAIN = 'After committing the merge, run Finish again.'

/**
 * The outcome of a Finish. Success lists the step output; a merge that stopped keeps git's output
 * (opOutcome already shows it for failures and pauses, not for conflicts) and says to run Finish again.
 */
export function finishOutcome(res: OpResult, branch: string): OpOutcome {
  const o = opOutcome(res, `Finish ${branch}`)
  if (o.kind === 'ok') return res.output ? { kind: 'ok', text: `${o.text}\n${res.output}` } : o
  const text = o.kind === 'conflicts' && res.output ? `${o.text}\n${res.output}` : o.text
  // Only a merge that is waiting for the user has something to run again; a plain failure does not.
  if (o.kind === 'failed') return { kind: o.kind, text }
  return { kind: o.kind, text: `${text}\n${FINISH_AGAIN}` }
}
