/** "just now", "5 min ago", "3 h ago", "2 d ago"; older than 30 days the local date. */
export function relativeDate(sec: number, nowMs: number): string {
  const d = nowMs / 1000 - sec
  if (d < 60) return 'just now'
  if (d < 3600) return `${Math.floor(d / 60)} min ago`
  if (d < 86400) return `${Math.floor(d / 3600)} h ago`
  if (d < 86400 * 30) return `${Math.floor(d / 86400)} d ago`
  return new Date(sec * 1000).toLocaleDateString()
}
