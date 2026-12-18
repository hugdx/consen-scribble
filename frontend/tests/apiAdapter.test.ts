import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const rt = vi.hoisted(() => ({
  ByName: vi.fn(),
  On: vi.fn(),
  Text: vi.fn(),
  SetText: vi.fn(),
  Minimise: vi.fn(),
  ToggleMaximise: vi.fn(),
  IsMaximised: vi.fn(),
  Quit: vi.fn(),
}))

vi.mock('@wailsio/runtime', () => ({
  Call: { ByName: rt.ByName },
  Events: { On: rt.On },
  Clipboard: { Text: rt.Text, SetText: rt.SetText },
  Window: { Minimise: rt.Minimise, ToggleMaximise: rt.ToggleMaximise, IsMaximised: rt.IsMaximised },
  Application: { Quit: rt.Quit },
}))

import { api, appWindow, onAskpassCancel, onCliRequest, onTerminalData } from '../src/api'

/** The callback the adapter registered for an event name. */
function handlerFor(name: string): (e: unknown) => void {
  const hit = rt.On.mock.calls.find((c) => c[0] === name)
  if (!hit) throw new Error(`no subscription for ${name}`)
  return hit[1]
}

beforeEach(() => {
  vi.resetAllMocks()
  for (const k of ['Minimise', 'ToggleMaximise', 'Quit', 'SetText'] as const) rt[k].mockResolvedValue(undefined)
  rt.ByName.mockResolvedValue(undefined)
  rt.On.mockReturnValue(() => {})
})

afterEach(() => vi.unstubAllGlobals())

describe('api adapter on @wailsio/runtime', () => {
  it('calls Go by main.App.<method>', async () => {
    await api.gitVersion()
    expect(rt.ByName).toHaveBeenCalledWith('main.App.GitVersion')
    await api.terminalResize('t1', 80, 24)
    expect(rt.ByName).toHaveBeenCalledWith('main.App.TerminalResize', 't1', 80, 24)
  })

  it('rejects with the Go error text', async () => {
    rt.ByName.mockRejectedValue(Object.assign(new Error('wrong passphrase'), { name: 'RuntimeError' }))
    await expect(api.answerPrompt('i', 'x', false, false)).rejects.toBe('wrong passphrase')
  })

  it('passes event data, not the event', () => {
    const cb = vi.fn()
    onTerminalData(cb)
    handlerFor('terminal:data')({ name: 'terminal:data', data: { id: 't1', data: 'aGk=' } })
    expect(cb).toHaveBeenCalledWith({ id: 't1', data: 'aGk=' })
  })

  it('askpass cancel passes the id', () => {
    const cb = vi.fn()
    onAskpassCancel(cb)
    handlerFor('askpass:cancel')({ name: 'askpass:cancel', data: { id: 'p7' } })
    expect(cb).toHaveBeenCalledWith('p7')
  })

  it('a non-Error rejection passes through unchanged', async () => {
    rt.ByName.mockRejectedValue('plain text')
    await expect(api.gitVersion()).rejects.toBe('plain text')
    const obj = { code: 7 }
    rt.ByName.mockRejectedValue(obj)
    await expect(api.gitVersion()).rejects.toBe(obj)
  })

  it('TypeError and ReferenceError map to their message', async () => {
    rt.ByName.mockRejectedValue(new TypeError('bad type'))
    await expect(api.gitVersion()).rejects.toBe('bad type')
    rt.ByName.mockRejectedValue(new ReferenceError('no such name'))
    await expect(api.gitVersion()).rejects.toBe('no such name')
  })

  it('cli:request has no payload', () => {
    const cb = vi.fn()
    onCliRequest(cb)
    handlerFor('cli:request')({ name: 'cli:request' })
    expect(cb).toHaveBeenCalledTimes(1)
  })

  it('unsubscribe calls the runtime off function', () => {
    const off = vi.fn()
    rt.On.mockReturnValue(off)
    const unsub = onCliRequest(() => {})
    unsub()
    expect(off).toHaveBeenCalledTimes(1)
  })

  it('clipboard uses the runtime and falls back to navigator.clipboard when it rejects', async () => {
    rt.Text.mockResolvedValue('hi')
    expect(await api.clipboardGetText()).toBe('hi')
    await api.clipboardSetText('x')
    expect(rt.SetText).toHaveBeenCalledWith('x')

    const readText = vi.fn().mockResolvedValue('nav')
    vi.stubGlobal('navigator', { clipboard: { readText } })
    rt.Text.mockRejectedValue(new Error('boom'))
    expect(await api.clipboardGetText()).toBe('nav')

    vi.stubGlobal('navigator', {})
    await expect(api.clipboardGetText()).rejects.toThrow('boom')
  })

  it('clipboardSetText falls back to navigator.clipboard, else rethrows', async () => {
    rt.SetText.mockRejectedValue(new Error('rt failed'))
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    await api.clipboardSetText('x')
    expect(writeText).toHaveBeenCalledWith('x')

    vi.stubGlobal('navigator', {})
    await expect(api.clipboardSetText('x')).rejects.toThrow('rt failed')
  })

  it('window controls never reject; isMaximised falls back to false', async () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    rt.Minimise.mockRejectedValue(new Error('m'))
    rt.ToggleMaximise.mockRejectedValue(new Error('t'))
    rt.Quit.mockRejectedValue(new Error('q'))
    rt.IsMaximised.mockRejectedValue(new Error('i'))
    await expect(appWindow.minimise()).resolves.toBeUndefined()
    await expect(appWindow.toggleMaximise()).resolves.toBeUndefined()
    await expect(appWindow.quit()).resolves.toBeUndefined()
    await expect(appWindow.isMaximised()).resolves.toBe(false)
    expect(warn).toHaveBeenCalledTimes(4)
    warn.mockRestore()
  })

  it('window controls go through the runtime', async () => {
    rt.IsMaximised.mockResolvedValue(true)
    await appWindow.minimise()
    await appWindow.toggleMaximise()
    expect(await appWindow.isMaximised()).toBe(true)
    await appWindow.quit()
    expect(rt.Minimise).toHaveBeenCalled()
    expect(rt.ToggleMaximise).toHaveBeenCalled()
    expect(rt.Quit).toHaveBeenCalled()
  })
})
