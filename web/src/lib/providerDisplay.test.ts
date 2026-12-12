// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { describe, expect, it } from 'bun:test'
import {
  customNodeSuffix,
  isCustomNodeId,
  modelRefDisplayName,
  providerDisplayName,
} from './providerDisplay'

const nodes = [
  { id: 'openai-compatible-chat-abc', name: 'My vLLM', prefix: 'vllm' },
  { id: 'openai-compatible-chat-Wildy', name: 'wildy.ai.id', prefix: 'wildy' },
  { id: 'anthropic-compatible-nara', name: 'Nara AI', prefix: 'nara' },
  { id: 'custom-embedding-voyage', name: 'Voyage', prefix: 'voyage' },
]

describe('customNodeSuffix', () => {
  it('strips the synthetic literal, keeping the chosen tail', () => {
    expect(customNodeSuffix('openai-compatible-chat-myprov')).toBe('myprov')
    expect(customNodeSuffix('openai-compatible-responses-myprov')).toBe('myprov')
    expect(customNodeSuffix('anthropic-compatible-myprov')).toBe('myprov')
    expect(customNodeSuffix('custom-embedding-myprov')).toBe('myprov')
  })

  it('returns null for registry ids and empty input', () => {
    expect(customNodeSuffix('deepseek')).toBeNull()
    expect(customNodeSuffix('')).toBeNull()
    expect(customNodeSuffix(undefined)).toBeNull()
    expect(isCustomNodeId('openai-compatible-chat-x')).toBe(true)
    expect(isCustomNodeId('openai')).toBe(false)
  })
})

describe('providerDisplayName', () => {
  it('shows node name with prefix as secondary hint', () => {
    expect(providerDisplayName('openai-compatible-chat-abc', nodes)).toBe('My vLLM · vllm')
    expect(providerDisplayName('anthropic-compatible-nara', nodes)).toBe('Nara AI · nara')
  })

  it('omits the prefix hint when it repeats the name', () => {
    expect(providerDisplayName('custom-embedding-voyage', nodes)).toBe('Voyage')
  })

  it('matches mixed-case node ids even when the caller lowercases', () => {
    expect(providerDisplayName('openai-compatible-chat-Wildy', nodes)).toBe('wildy.ai.id · wildy')
    expect(providerDisplayName('openai-compatible-chat-wildy', nodes)).toBe('wildy.ai.id · wildy')
  })

  it('degrades an unknown custom id to its suffix, never the raw id', () => {
    expect(providerDisplayName('openai-compatible-chat-gone')).toBe('gone')
    expect(providerDisplayName('openai-compatible-chat-gone', [])).toBe('gone')
  })

  it('resolves catalog providers by id and case-insensitively', () => {
    expect(providerDisplayName('deepseek')).toBe('DeepSeek')
    expect(providerDisplayName('DeepSeek')).toBe('DeepSeek')
  })

  it('passes unknown ids through and renders missing as unknown', () => {
    expect(providerDisplayName('some-unknown-provider')).toBe('some-unknown-provider')
    expect(providerDisplayName(undefined)).toBe('unknown')
    expect(providerDisplayName('')).toBe('unknown')
  })
})

describe('modelRefDisplayName', () => {
  it('swaps a raw node id segment for the node prefix', () => {
    expect(modelRefDisplayName('openai-compatible-chat-abc/llama-3', nodes)).toBe('vllm/llama-3')
    expect(modelRefDisplayName('openai-compatible-chat-wildy/gpt-x', nodes)).toBe('wildy/gpt-x')
  })

  it('keeps model ids containing slashes intact', () => {
    expect(modelRefDisplayName('anthropic-compatible-nara/org/model-v2', nodes)).toBe(
      'nara/org/model-v2'
    )
  })

  it('falls back to the suffix without the node row', () => {
    expect(modelRefDisplayName('openai-compatible-chat-gone/model-1')).toBe('gone/model-1')
  })

  it('leaves prefix refs, registry refs and bare models unchanged', () => {
    expect(modelRefDisplayName('nara/model-1', nodes)).toBe('nara/model-1')
    expect(modelRefDisplayName('deepseek/deepseek-chat', nodes)).toBe('deepseek/deepseek-chat')
    expect(modelRefDisplayName('gpt-4o', nodes)).toBe('gpt-4o')
    expect(modelRefDisplayName('', nodes)).toBe('')
  })
})
