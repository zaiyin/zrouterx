// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
/**
 * Display labels for provider identity.
 *
 * Custom compatible nodes persist under a synthetic id
 * ("openai-compatible-chat-<suffix>", "anthropic-compatible-<suffix>",
 * "custom-embedding-<suffix>") that is also their routing key. That id is
 * an identifier, not a label: the dashboard shows the node's configured
 * name (with its model-id prefix as a secondary hint) wherever a provider
 * is named for a human. The stored id never changes — this module only
 * decides what a label reads.
 */
import { PROVIDER_CATALOG } from './providers'

export interface ProviderNodeLike {
  id: string
  name?: string
  prefix?: string
}

// Longest first so "openai-compatible-chat-" wins over "openai-compatible-"
// and the apiType segment is never mistaken for the user's suffix.
const CUSTOM_NODE_LITERALS = [
  'openai-compatible-chat-',
  'openai-compatible-responses-',
  'anthropic-compatible-',
  'custom-embedding-',
  'openai-compatible-',
]

/** The user-chosen tail of a custom node id, or null for a registry id. */
export function customNodeSuffix(providerId?: string | null): string | null {
  const id = (providerId || '').trim()
  if (!id) return null
  const lower = id.toLowerCase()
  for (const literal of CUSTOM_NODE_LITERALS) {
    if (lower.startsWith(literal) && id.length > literal.length) {
      return id.slice(literal.length)
    }
  }
  return null
}

export function isCustomNodeId(providerId?: string | null): boolean {
  return customNodeSuffix(providerId) !== null
}

function findNode(
  id: string,
  nodes?: ProviderNodeLike[]
): ProviderNodeLike | undefined {
  const lower = id.toLowerCase()
  return nodes?.find(
    (n) => n?.id === id || n?.id?.toLowerCase().trim() === lower
  )
}

/**
 * Resolve a stored provider id to the label the dashboard shows.
 *
 * A custom node reads as its configured name, with the model-id prefix
 * appended when it adds information ("Nara AI · nara"). Lookups fold case
 * so a lowercased caller key ("...-wildy") still matches the stored node
 * row ("...-Wildy"). A custom id whose node row is not at hand (deleted
 * node, view without the node list) degrades to its suffix — the part the
 * operator chose — never the raw synthetic id. Registry providers resolve
 * through the catalog; unknown ids pass through unchanged.
 */
export function providerDisplayName(
  providerId?: string | null,
  nodes?: ProviderNodeLike[]
): string {
  const id = (providerId || '').trim()
  if (!id) return 'unknown'
  const node = findNode(id, nodes)
  if (node) {
    const name = node.name?.trim()
    const prefix = node.prefix?.trim()
    if (name && prefix && prefix.toLowerCase() !== name.toLowerCase()) {
      return `${name} · ${prefix}`
    }
    if (name) return name
    if (prefix) return prefix
  }
  const lower = id.toLowerCase()
  const cat = PROVIDER_CATALOG.find(
    (p) =>
      p.id === id ||
      p.alias === id ||
      p.id.toLowerCase() === lower ||
      p.alias?.toLowerCase() === lower
  )
  if (cat?.name) return cat.name
  return customNodeSuffix(id) ?? id
}

/**
 * Display form of a stored model reference ("<provider>/<model>").
 *
 * Combo members and ACL entries may carry the raw custom node id as their
 * provider segment; the label swaps it for the node's prefix (the form
 * the picker writes today), falling back to the id suffix when the node
 * row is not at hand. References that already use a prefix, a registry
 * alias, or a bare model id pass through unchanged — the stored value is
 * never rewritten, only its label.
 */
export function modelRefDisplayName(
  ref?: string | null,
  nodes?: ProviderNodeLike[]
): string {
  const value = (ref || '').trim()
  if (!value) return value
  const slash = value.indexOf('/')
  if (slash <= 0) return value
  const head = value.slice(0, slash)
  const rest = value.slice(slash + 1)
  const node = findNode(head, nodes)
  if (node) {
    const prefix = node.prefix?.trim()
    if (prefix) return `${prefix}/${rest}`
    const suffix = customNodeSuffix(head)
    if (suffix) return `${suffix}/${rest}`
    return value
  }
  const suffix = customNodeSuffix(head)
  return suffix ? `${suffix}/${rest}` : value
}
