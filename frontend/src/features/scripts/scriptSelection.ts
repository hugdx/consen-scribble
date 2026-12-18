import type { Scoped } from '../submodules/submoduleText'
import { selectionFor } from './scriptText'

let current: Scoped<string[]> | null = null

/** The History view reports the commits a script run would get (stash rows excluded). */
export function setScriptSelection(root: string, hashes: string[]): void { current = { root, value: hashes } }

/** The reported commits when they belong to `root`, else none. */
export function getScriptSelection(root: string): string[] { return selectionFor(current, root) }
