import type { MessagePrompt } from '../../api/types'

export function promptTitle(p: MessagePrompt): string {
  if (p.action === 'reword') return `Reword commit ${p.hash.slice(0, 8)}`
  if (p.action === 'squash' || p.action === 'fixup' || p.comments.includes('This is a combination of')) {
    return 'Combine commits: edit the message'
  }
  return 'Edit commit message'
}
