/** Pure helpers for avatars: initials, a stable colour and the local image address. */

const LETTER_OR_DIGIT = /[\p{L}\p{N}]/u

/** The first letter or digit of a word, or ''. */
function firstChar(word: string): string {
  for (const ch of word) if (LETTER_OR_DIGIT.test(ch)) return ch
  return ''
}

/** Up to two upper-case characters: first and last word of the name, else the e-mail's first character, else '?'. */
export function avatarInitials(name: string, email: string): string {
  const words = name.normalize('NFC').split(/\s+/).map(firstChar).filter(Boolean)
  if (words.length > 0) {
    const pick = words.length === 1 ? words[0] : words[0] + words[words.length - 1]
    return pick.toUpperCase()
  }
  const e = firstChar(email.normalize('NFC').trim())
  return e ? e.toUpperCase() : '?'
}

/** fnv1a(lower(trim(email))) % 8: which graph lane colour the avatar uses. */
export function avatarColorIndex(email: string): number {
  const bytes = new TextEncoder().encode(email.trim().toLowerCase())
  let h = 0x811c9dc5
  for (const b of bytes) h = Math.imul(h ^ b, 0x01000193) >>> 0
  return h % 8
}

/**
 * Where the image comes from: the local middleware, which asks the provider only when avatars are on.
 * Twice the pixel size is asked for (sharp on 2x screens). '' when there is nothing to fetch.
 */
export function avatarSrc(provider: string, email: string, px: number): string {
  if (provider !== 'gravatar' && provider !== 'custom') return ''
  if (email.trim() === '') return ''
  return `/_consen/avatar?email=${encodeURIComponent(email)}&size=${px * 2}`
}
