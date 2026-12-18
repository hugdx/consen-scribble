/** Pure helpers for avatars: initials, a stable colour and the local image address. */

const LETTER_OR_DIGIT = /[\p{L}\p{N}]/u

/** The first letter or digit of a word, upper-cased and cut to one code point (ß gives S, the ﬁ ligature gives F), or ''. */
function firstChar(word: string): string {
  for (const ch of word) if (LETTER_OR_DIGIT.test(ch)) return Array.from(ch.toUpperCase())[0]
  return ''
}

/** Up to two upper-case characters: first and last word of the name, else the e-mail's first character, else '?'. */
export function avatarInitials(name: string, email: string): string {
  const words = name.normalize('NFC').split(/\s+/).map(firstChar).filter(Boolean)
  if (words.length > 0) {
    return words.length === 1 ? words[0] : words[0] + words[words.length - 1]
  }
  const e = firstChar(email.normalize('NFC').trim())
  return e || '?'
}

/** fnv1a(lower(trim(email))) % 8: which graph lane colour the avatar uses. */
export function avatarColorIndex(email: string): number {
  return fnv1a(email.trim().toLowerCase()) % 8
}

function fnv1a(text: string): number {
  let h = 0x811c9dc5
  for (const b of new TextEncoder().encode(text)) h = Math.imul(h ^ b, 0x01000193) >>> 0
  return h
}

/**
 * Where the image comes from: the local middleware, which asks the provider only when avatars are on.
 * Twice the pixel size is asked for (sharp on 2x screens). '' when there is nothing to fetch.
 * p, v (a hash of the custom template) and n (bumped after Clear cache) are ignored by the middleware; they
 * only make the address differ, so images already on screen reload when the provider, template or cache changes.
 */
export function avatarSrc(provider: string, email: string, px: number, customUrl: string, epoch = 0): string {
  if (provider !== 'gravatar' && provider !== 'custom') return ''
  if (email.trim() === '') return ''
  const v = fnv1a(customUrl).toString(16).padStart(8, '0')
  return `/_consen/avatar?email=${encodeURIComponent(email)}&size=${px * 2}&p=${provider}&v=${v}${epoch > 0 ? `&n=${epoch}` : ''}`
}

/** The provider the Settings radio shows: custom while it is picked but not applied, else the saved one. */
export function avatarShown(saved: { provider: string } | undefined, pickedCustom: boolean): string {
  return pickedCustom ? 'custom' : saved?.provider ?? 'off'
}

/** True when a custom choice differs from what is saved, so Apply has something to do. */
export function avatarUrlChanged(saved: { provider: string; customUrl: string } | undefined, shown: string, url: string): boolean {
  return shown === 'custom' && (saved?.provider !== 'custom' || url !== saved.customUrl)
}

/** An image is hidden only after it failed for this very address; a new address gets a fresh try. */
export function avatarImageVisible(src: string, failedSrc: string): boolean {
  return src !== '' && src !== failedSrc
}
