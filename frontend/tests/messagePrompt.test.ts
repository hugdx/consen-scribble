import { describe, expect, it } from 'vitest'
import { promptTitle } from '../src/features/rebase/messagePrompt'
import type { MessagePrompt } from '../src/api/types'

const p = (x: Partial<MessagePrompt>): MessagePrompt => ({ id: '1', action: '', hash: '', message: '', comments: '', ...x })

describe('promptTitle', () => {
  it('reword shows the short hash', () =>
    expect(promptTitle(p({ action: 'reword', hash: '0123456789abcdef' }))).toBe('Reword commit 01234567'))
  it('fixup / squash combine', () => {
    expect(promptTitle(p({ action: 'fixup', comments: '# This is a combination of 2 commits.' }))).toBe('Combine commits: edit the message')
    expect(promptTitle(p({ action: 'squash' }))).toBe('Combine commits: edit the message')
  })
  it('combination comment without action', () =>
    expect(promptTitle(p({ comments: '# This is a combination of 3 commits.' }))).toBe('Combine commits: edit the message'))
  it('default', () => expect(promptTitle(p({ action: '' }))).toBe('Edit commit message'))
})
