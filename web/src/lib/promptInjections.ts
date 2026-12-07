// Prompt Injection helpers (9Router Pro Priority 3): the chat-script text
// format the editor uses, and the one-line summaries the list renders.
// Pure functions, covered by promptInjections.test.ts.
import type { PromptInjection, PromptInjectionLayer, PromptScriptTurn } from '../api/client'

/** One turn per block: a `user:` / `assistant:` header line, then the turn's
 * content (which may span lines) until the next header. */
export function parseScriptText(text: string): { turns: PromptScriptTurn[]; error?: string } {
  const turns: PromptScriptTurn[] = []
  let current: PromptScriptTurn | null = null
  for (const rawLine of text.split('\n')) {
    const header = /^(user|assistant):\s*(.*)$/.exec(rawLine)
    if (header) {
      if (current) turns.push(current)
      current = { role: header[1], content: header[2] }
    } else if (current) {
      current.content += (current.content ? '\n' : '') + rawLine
    } else if (rawLine.trim() !== '') {
      return { turns, error: 'Tulis tiap turn diawali "user:" atau "assistant:".' }
    }
  }
  if (current) turns.push(current)
  const cleaned = turns.map((t) => ({ role: t.role, content: t.content.trim() }))
  if (cleaned.some((t) => t.content === '')) {
    return { turns: cleaned, error: 'Tiap turn harus punya isi.' }
  }
  if (cleaned.length === 0) {
    return { turns: cleaned, error: 'Isi minimal satu turn.' }
  }
  if (cleaned.length > 20) {
    return { turns: cleaned, error: 'Maksimal 20 turn.' }
  }
  return { turns: cleaned }
}

export function formatScriptTurns(turns: PromptScriptTurn[]): string {
  return turns.map((t) => `${t.role}: ${t.content}`).join('\n')
}

export function summarizeInjection(inj: PromptInjection): string {
  if (inj.kind === 'script') {
    return `script · ${(inj.turns || []).length} turn`
  }
  return `system · ${inj.position === 'prepend' ? 'prepend' : 'append'}`
}

export function layerLabel(layer: PromptInjectionLayer): string {
  switch (layer.source) {
    case 'global':
      return `Global (${layer.position === 'prepend' ? 'prepend' : 'append'})`
    case 'key':
      return 'Per-key'
    case 'target':
      return `${layer.targetType === 'combo' ? 'Combo' : 'Model'} ${layer.target ?? ''}`.trim()
    default:
      return layer.source
  }
}
