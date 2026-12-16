<!-- 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { onMount } from 'svelte'
  import Card from '../lib/ui/Card.svelte'
  import Button from '../lib/ui/Button.svelte'
  import UsageChart from './analytics/UsageChart.svelte'
  import { api, type MonitoringResponse, type ProviderNode } from '../api/client'
  import { providerDisplayName } from '../lib/providerDisplay'
  import { t } from '../lib/i18n.svelte'

  type Period = '1d' | '7d' | '30d' | '90d'

  const PERIODS: { value: Period; label: string }[] = [
    { value: '1d', label: '24h' },
    { value: '7d', label: '7d' },
    { value: '30d', label: '30d' },
    { value: '90d', label: '90d' },
  ]

  let period = $state<Period>('30d')
  let viewMode = $state<'tokens' | 'costs'>('tokens')
  let hourly = $state(false)
  let data = $state<MonitoringResponse | null>(null)
  let providerNodes = $state<ProviderNode[]>([])
  let filterKey = $state('')
  let filterIp = $state('')
  let loading = $state(true)
  let error = $state('')

  async function load() {
    loading = true
    error = ''
    try {
      const [monitoring, nodes] = await Promise.all([
        api.getMonitoring(period, filterKey.trim(), filterIp.trim()),
        api.getProviderNodes().catch(() => [] as ProviderNode[]),
      ])
      data = monitoring
      providerNodes = nodes
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to load monitoring data.'
    } finally {
      loading = false
    }
  }

  onMount(load)

  function changePeriod(next: Period) {
    if (next === period) return
    period = next
    load()
  }

  function formatUptime(seconds: number): string {
    if (seconds < 60) return `${Math.floor(seconds)}s`
    const minutes = Math.floor(seconds / 60)
    if (minutes < 60) return `${minutes}m`
    const hours = Math.floor(minutes / 60)
    if (hours < 48) return `${hours}h ${minutes % 60}m`
    const days = Math.floor(hours / 24)
    return `${days}d ${hours % 24}h`
  }

  function formatCost(cost: number): string {
    return `$${cost.toFixed(4)}`
  }

  function formatMs(ms: number): string {
    return ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${Math.round(ms)}ms`
  }

  function formatGB(gb: number): string {
    return `${gb.toFixed(1)} GB`
  }
</script>

<div class="space-y-5">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <p class="text-sm text-text-muted">
      Live overview of this gateway — every number below comes from the usage ledger, the
      database, or the host itself. An empty window shows zeros, never estimates.
    </p>
    <div class="flex items-center gap-2">
      <div class="flex overflow-hidden rounded-[10px] border border-border" role="group" aria-label="Period">
        {#each PERIODS as p (p.value)}
          <button
            type="button"
            class="px-3 py-1.5 text-sm transition-colors {period === p.value
              ? 'bg-primary text-white'
              : 'bg-surface text-text-muted hover:bg-surface-2'}"
            onclick={() => changePeriod(p.value)}
          >
            {p.label}
          </button>
        {/each}
      </div>
      <Button variant="secondary" onclick={load} disabled={loading}>Refresh</Button>
    </div>
  </div>

  {#if loading && !data}
    <div class="flex min-h-[40vh] items-center justify-center text-text-muted">Loading monitoring data…</div>
  {:else if error && !data}
    <Card title="Failed to load">
      <p class="text-sm text-text-muted">{error}</p>
      <div class="mt-3">
        <Button onclick={load}>Retry</Button>
      </div>
    </Card>
  {:else if data}
    <!-- Headline totals -->
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      {#each [
        { label: 'Providers', value: data.counts.providers, icon: 'dns' },
        { label: 'Proxy Pools', value: data.counts.proxyPools, icon: 'lan' },
        { label: 'Combos', value: data.counts.combos, icon: 'layers' },
        { label: 'API Keys', value: data.counts.apiKeys, icon: 'key' },
      ] as stat (stat.label)}
        <Card padding="sm">
          <div class="flex items-center gap-3">
            <span class="material-symbols-outlined text-[22px] text-brand-500" aria-hidden="true">{stat.icon}</span>
            <div>
              <div class="text-2xl font-semibold leading-none text-text-main">{stat.value.toLocaleString()}</div>
              <div class="mt-1 text-xs text-text-muted">{stat.label}</div>
            </div>
          </div>
        </Card>
      {/each}
    </div>

    <!-- Server (VPS specs) -->
    <Card title="Server" subtitle="The host this gateway runs on">
      <div class="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-6">
        <div>
          <div class="text-lg font-semibold text-text-main">{data.server.cpuCores}</div>
          <div class="text-xs text-text-muted">CPU cores</div>
        </div>
        <div>
          <div class="text-lg font-semibold text-text-main">{data.server.memAllocMB.toFixed(0)} MB</div>
          <div class="text-xs text-text-muted">Gateway memory in use</div>
        </div>
        <div>
          <div class="text-lg font-semibold text-text-main">{data.server.memSysMB.toFixed(0)} MB</div>
          <div class="text-xs text-text-muted">Gateway memory reserved</div>
        </div>
        <div>
          <div class="text-lg font-semibold text-text-main">
            {#if data.server.diskTotalGB > 0}
              {formatGB(data.server.diskFreeGB)} / {formatGB(data.server.diskTotalGB)}
            {:else}
              —
            {/if}
          </div>
          <div class="text-xs text-text-muted">Disk free / total</div>
        </div>
        <div>
          <div class="text-lg font-semibold text-text-main">{formatUptime(data.server.uptimeSeconds)}</div>
          <div class="text-xs text-text-muted">Gateway uptime</div>
        </div>
        <div>
          <div class="text-lg font-semibold text-text-main">{data.server.goVersion}</div>
          <div class="text-xs text-text-muted">Go runtime</div>
        </div>
      </div>
      {#if data.server.diskPath}
        <p class="mt-3 text-xs text-text-subtle">Disk measured on {data.server.diskPath}</p>
      {/if}
    </Card>

    <!-- Usage chart -->
    <Card title="Usage trend" subtitle="Tokens or cost per bucket for the selected window">
      {#snippet action()}
        <div class="flex overflow-hidden rounded-[10px] border border-border" role="group" aria-label="Chart metric">
          <button
            type="button"
            class="px-3 py-1 text-sm transition-colors {viewMode === 'tokens'
              ? 'bg-primary text-white'
              : 'bg-surface text-text-muted hover:bg-surface-2'}"
            onclick={() => (viewMode = 'tokens')}
          >
            Tokens
          </button>
          <button
            type="button"
            class="px-3 py-1 text-sm transition-colors {viewMode === 'costs'
              ? 'bg-primary text-white'
              : 'bg-surface text-text-muted hover:bg-surface-2'}"
            onclick={() => (viewMode = 'costs')}
          >
            Cost
          </button>
        </div>
      {/snippet}
      <UsageChart {period} bind:viewMode bind:hourly />
    </Card>

    <div class="grid gap-5 lg:grid-cols-2">
      <!-- Most-used providers -->
      <Card title="Most-used providers" subtitle="By requests in the selected window">
        {#if data.topProviders.length === 0}
          <p class="text-sm text-text-muted">No requests in this window yet.</p>
        {:else}
          <ul class="divide-y divide-border-subtle">
            {#each data.topProviders as row, i (row.provider)}
              <li class="flex items-center justify-between gap-3 py-2.5">
                <div class="min-w-0">
                  <span class="mr-2 text-xs font-semibold text-text-subtle">#{i + 1}</span>
                  <span class="font-medium text-text-main" title={row.provider}>{providerDisplayName(row.provider, providerNodes)}</span>
                  <span class="ml-2 text-xs text-text-muted">{row.requests.toLocaleString()} req</span>
                </div>
                <div class="shrink-0 text-right text-sm">
                  <div class="text-text-main">{row.tokens.toLocaleString()} tokens</div>
                  <div class="text-xs text-text-muted">
                    {formatCost(row.cost)}{#if row.errors > 0} · {row.errors.toLocaleString()} errors{/if}
                  </div>
                </div>
              </li>
            {/each}
          </ul>
        {/if}
      </Card>

      <!-- Fastest providers -->
      <Card title="Fastest providers" subtitle="Mean end-to-end latency, providers with at least 3 timed requests">
        {#if data.fastestProviders.length === 0}
          <p class="text-sm text-text-muted">Not enough timed requests yet — a provider needs 3 samples to rank.</p>
        {:else}
          <ul class="divide-y divide-border-subtle">
            {#each data.fastestProviders as row, i (row.provider)}
              <li class="flex items-center justify-between gap-3 py-2.5">
                <div class="min-w-0">
                  <span class="mr-2 text-xs font-semibold text-text-subtle">#{i + 1}</span>
                  <span class="font-medium text-text-main" title={row.provider}>{providerDisplayName(row.provider, providerNodes)}</span>
                  <span class="ml-2 text-xs text-text-muted">{row.samples} samples</span>
                </div>
                <div class="shrink-0 text-right text-sm">
                  <div class="text-text-main">{formatMs(row.avgMs)}</div>
                  <div class="text-xs text-text-muted">TTFT {formatMs(row.avgTtftMs)}</div>
                </div>
              </li>
            {/each}
          </ul>
        {/if}
      </Card>

      <!-- Most-used models -->
      <Card title="Most-used models" subtitle="By tokens in the selected window">
        {#if data.topModels.length === 0}
          <p class="text-sm text-text-muted">No requests in this window yet.</p>
        {:else}
          <ul class="divide-y divide-border-subtle">
            {#each data.topModels as row, i (`${row.provider}/${row.model}`)}
              <li class="flex items-center justify-between gap-3 py-2.5">
                <div class="min-w-0 truncate">
                  <span class="mr-2 text-xs font-semibold text-text-subtle">#{i + 1}</span>
                  <span class="font-medium text-text-main" title="{row.provider}/{row.model}">{providerDisplayName(row.provider, providerNodes)}/{row.model}</span>
                  <span class="ml-2 text-xs text-text-muted">{row.requests.toLocaleString()} req</span>
                </div>
                <div class="shrink-0 text-right text-sm">
                  <div class="text-text-main">{row.tokens.toLocaleString()} tokens</div>
                  <div class="text-xs text-text-muted">{formatCost(row.cost)}</div>
                </div>
              </li>
            {/each}
          </ul>
        {/if}
      </Card>

      <!-- Most-used API keys -->
      <Card title="Most-used API keys" subtitle="By tokens in the selected window">
        {#if data.topKeys.length === 0}
          <p class="text-sm text-text-muted">No keyed requests in this window yet.</p>
        {:else}
          <ul class="divide-y divide-border-subtle">
            {#each data.topKeys as row, i (row.clientKey)}
              <li class="flex items-center justify-between gap-3 py-2.5">
                <div class="min-w-0 truncate">
                  <span class="mr-2 text-xs font-semibold text-text-subtle">#{i + 1}</span>
                  <span class="font-medium text-text-main">{row.name || row.clientKey}</span>
                  {#if row.name}
                    <span class="ml-2 font-mono text-xs text-text-muted">{row.clientKey}</span>
                  {/if}
                  <span class="ml-2 text-xs text-text-muted">{row.requests.toLocaleString()} req</span>
                </div>
                <div class="shrink-0 text-right text-sm">
                  <div class="text-text-main">{row.tokens.toLocaleString()} tokens</div>
                </div>
              </li>
            {/each}
          </ul>
        {/if}
      </Card>
    </div>

    <!-- Token tracking: active keys, who called from where, destination -->
    <Card title={t('Token tracking')} subtitle={t('Who spent tokens, from which IP, and where they went')}>
      <div class="mb-4 flex flex-wrap items-center gap-2">
        <input class="rounded-[10px] border border-border bg-surface px-3 py-1.5 text-sm text-text-main" placeholder={t('Filter by masked key')} bind:value={filterKey} />
        <input class="rounded-[10px] border border-border bg-surface px-3 py-1.5 text-sm text-text-main" placeholder={t('Filter by client IP')} bind:value={filterIp} />
        <Button variant="secondary" onclick={load} disabled={loading}>{t('Apply filter')}</Button>
      </div>

      <h3 class="mb-2 text-sm font-semibold text-text-main">{t('Active API keys')}</h3>
      {#if !data.activeKeys || data.activeKeys.length === 0}
        <p class="text-sm text-text-muted">{t('No active API keys.')}</p>
      {:else}
        <ul class="mb-5 divide-y divide-border-subtle">
          {#each data.activeKeys as row (row.maskedKey)}
            <li class="flex items-center justify-between gap-3 py-2.5">
              <div class="min-w-0 truncate">
                <span class="font-medium text-text-main">{row.name || row.maskedKey}</span>
                <span class="ml-2 font-mono text-xs text-text-muted">{row.maskedKey}</span>
                <div class="text-xs text-text-muted">
                  {t('Last used')}: {row.lastUsedAt ? new Date(row.lastUsedAt).toLocaleString() : t('Never')}
                  {#if row.ips.length > 0} · IP: {row.ips.join(', ')}{/if}
                </div>
              </div>
              <div class="shrink-0 text-right text-sm">
                <div class="text-text-main">{row.totalTokens.toLocaleString()} tokens</div>
                <div class="text-xs text-text-muted">{row.requests.toLocaleString()} req</div>
              </div>
            </li>
          {/each}
        </ul>
      {/if}

      <h3 class="mb-2 text-sm font-semibold text-text-main">{t('Recent token usage')}</h3>
      {#if !data.recentUsage || data.recentUsage.length === 0}
        <p class="text-sm text-text-muted">{t('No token usage recorded in this window yet.')}</p>
      {:else}
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead>
              <tr class="border-b border-border text-xs text-text-muted">
                <th class="py-2 pr-3 font-medium">{t('Last used')}</th>
                <th class="py-2 pr-3 font-medium">{t('Client')}</th>
                <th class="py-2 pr-3 font-medium">IP</th>
                <th class="py-2 pr-3 font-medium">{t('Destination')}</th>
                <th class="py-2 text-right font-medium">Tokens</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border-subtle">
              {#each data.recentUsage as row, i (`${row.timestamp}-${i}`)}
                <tr>
                  <td class="whitespace-nowrap py-2 pr-3 text-text-muted">{new Date(row.timestamp).toLocaleString()}</td>
                  <td class="py-2 pr-3 text-text-main">{row.clientName || row.clientKey || '—'}</td>
                  <td class="py-2 pr-3 font-mono text-xs text-text-main">{row.clientIp || '—'}</td>
                  <td class="py-2 pr-3 text-text-main">{providerDisplayName(row.provider, providerNodes)}/{row.model}{#if row.comboName} <span class="text-xs text-text-muted">({row.comboName})</span>{/if}</td>
                  <td class="whitespace-nowrap py-2 text-right text-text-main">{row.promptTokens.toLocaleString()} + {row.completionTokens.toLocaleString()} = {row.totalTokens.toLocaleString()}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </Card>
  {/if}
</div>
