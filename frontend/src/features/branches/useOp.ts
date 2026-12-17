import { useCallback } from 'react'
import type { OpResult } from '../../api'
import { useRepo } from '../../state/repo'
import { askResolveConflicts } from '../conflicts/conflictsStore'
import { opOutcome, type OpOutcome } from './opOutcome'

/** Reports an outcome: info for ok / stopped, error otherwise; conflicts open the resolver. */
export function reportOutcome(notify: (text: string, kind?: 'info' | 'error') => void, o: OpOutcome): void {
  notify(o.text, o.kind === 'ok' || o.kind === 'stopped' ? 'info' : 'error')
  if (o.kind === 'conflicts') askResolveConflicts()
}

/**
 * Runs an operation that may stop part-way and reports its outcome: completed
 * and paused (edit / break) as info, conflicts and failures as errors.
 */
export function useOp(): (fn: () => Promise<OpResult>, what: string, describe?: (res: OpResult) => OpOutcome) => Promise<OpResult | undefined> {
  const { run, notify } = useRepo()
  return useCallback(async (fn, what, describe) => {
    const res = await run(fn)
    if (!res) return undefined
    const o = describe ? describe(res) : opOutcome(res, what)
    reportOutcome(notify, o)
    return res
  }, [run, notify])
}
