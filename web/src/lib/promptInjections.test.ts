import { describe, expect, it } from 'bun:test'
import { formatScriptTurns, layerLabel, parseScriptText, summarizeInjection } from './promptInjections'

describe('parseScriptText', () => {
  it('parses user/assistant turns, multiline content included', () => {
    const { turns, error } = parseScriptText('user: Hello\nline two\nassistant: Hi there')
    expect(error).toBeUndefined()
    expect(turns).toEqual([
      { role: 'user', content: 'Hello\nline two' },
      { role: 'assistant', content: 'Hi there' },
    ])
  })

  it('rejects text before the first header', () => {
    const { error } = parseScriptText('Hello\nuser: Hi')
    expect(error).toBeDefined()
  })

  it('rejects empty turns', () => {
    const { error } = parseScriptText('user: \nassistant: Hi')
    expect(error).toBeDefined()
  })

  it('round-trips through formatScriptTurns', () => {
    const turns = [
      { role: 'user', content: 'Hello' },
      { role: 'assistant', content: 'Hi' },
    ]
    expect(parseScriptText(formatScriptTurns(turns)).turns).toEqual(turns)
  })
})

describe('summarizeInjection / layerLabel', () => {
  it('summarizes both kinds', () => {
    expect(
      summarizeInjection({
        id: '1', targetType: 'model', target: 'x', kind: 'system', position: 'prepend',
        content: 'c', enabled: true, createdAt: '', updatedAt: '',
      }),
    ).toBe('system · prepend')
    expect(
      summarizeInjection({
        id: '1', targetType: 'combo', target: 'x', kind: 'script', position: 'append',
        content: '', turns: [{ role: 'user', content: 'a' }], enabled: true, createdAt: '', updatedAt: '',
      }),
    ).toBe('script · 1 turn')
  })

  it('labels preview layers', () => {
    expect(layerLabel({ source: 'global', kind: 'system', position: 'prepend', enabled: true })).toBe('Global (prepend)')
    expect(layerLabel({ source: 'key', kind: 'system', enabled: true })).toBe('Per-key')
    expect(layerLabel({ source: 'target', targetType: 'combo', target: 'Gretonger', kind: 'script', enabled: true })).toBe('Combo Gretonger')
  })
})
