import { createRefreshGate, type RefreshGate } from './refreshGate'

let target: () => void = () => {}

/** Open dialogs hold this gate; background refreshes wait until the last one closes. */
export const dialogGate: RefreshGate = createRefreshGate(() => target())

/** The function the gate calls to refresh (set by RepoProvider). */
export function setDialogGateTarget(fn: () => void): void { target = fn }
