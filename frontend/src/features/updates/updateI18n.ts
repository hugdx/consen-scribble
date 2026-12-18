import type { TFunction } from 'i18next'
import type { UpdateResult } from '../../api/types'
import { updateMessage } from './updateText'

/** The result line of a check, translated. The typed `t` rejects the key union; every key is in both catalogues (updateSession.test.ts). */
export function resultText(r: UpdateResult, t: TFunction): string {
  const m = updateMessage(r)
  return String(t(m.key as 'updates.available', m.params as never))
}
