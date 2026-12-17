import { useCallback } from 'react'
import type { OpResult } from '../../api'
import { useRepo } from '../../state/repo'
import { askResolveConflicts } from '../conflicts/conflictsStore'
import { opOutcome } from './opOutcome'

/**
 * Runs an operation that may stop part-way and reports its outcome: completed
 * and paused (edit / break) as info, conflicts and failures as errors.
 */
export function useOp(): (fn: () => Promise<OpResult>, what: string) => Promise<OpResult | undefined> {
  const { run, notify } = useRepo()
  return useCallback(async (fn, what) => {
    const res = await run(fn)
    if (!res) return undefined
    const o = opOutcome(res, what)
    notify(o.text, o.kind === 'ok' || o.kind === 'stopped' ? 'info' : 'error')
    if (o.kind === 'conflicts') askResolveConflicts()
    return res
  }, [run, notify])
}
