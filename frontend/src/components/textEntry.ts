/** The part of a DOM element that `isTextEntry` looks at (keeps the module free of DOM types). */
export interface EntryTarget { tagName?: string; type?: string; readOnly?: boolean }

/**
 * True when a key event comes from an editable single-line text field. Dialogs use it to start
 * their action on Enter only there: Enter on a radio, checkbox or button must keep its own meaning,
 * and a textarea needs Enter for new lines.
 */
export function isTextEntry(target: EntryTarget | null | undefined): boolean {
  if (!target || target.tagName?.toUpperCase() !== 'INPUT') return false
  if (target.readOnly) return false
  const type = (target.type ?? '').toLowerCase()
  return type === '' || type === 'text' || type === 'search'
}
