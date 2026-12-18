/** camelCase of the words of an English catalogue text: the key of the translation of a shortcut label, a shortcut group or a confirmation group. */
export const slug = (s: string) => s.split(/[^A-Za-z0-9]+/).filter(Boolean)
  .map((w, i) => (i === 0 ? w.charAt(0).toLowerCase() : w.charAt(0).toUpperCase()) + w.slice(1)).join('')
