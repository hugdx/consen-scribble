import type { SettingsPage } from '../features/settings/SettingsDialog'

let sink: ((p: SettingsPage) => void) | null = null

/** Shell installs the function that opens Settings on a page (and removes it on unmount). */
export function setSettingsPageSink(fn: ((p: SettingsPage) => void) | null): void { sink = fn }

/** Opens Settings on `p` from anywhere (a toolbar menu, for example). */
export function openSettingsPage(p: SettingsPage): void { sink?.(p) }
