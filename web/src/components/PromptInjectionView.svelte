<!-- 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { onMount } from 'svelte'
  import Card from '../lib/ui/Card.svelte'
  import Toggle from '../lib/ui/Toggle.svelte'
  import Modal from '../lib/ui/Modal.svelte'
  import Button from '../lib/ui/Button.svelte'
  import { api, type APIKey, type Combo, type PromptInjection, type PromptInjectionLayer } from '../api/client'
  import { formatScriptTurns, layerLabel, parseScriptText, summarizeInjection } from '../lib/promptInjections'

  interface Props {
    combos?: Combo[]
    apiKeys?: APIKey[]
  }

  let { combos = [], apiKeys = [] }: Props = $props()

  let injections = $state<PromptInjection[]>([])
  let loading = $state(true)
  let error = $state('')
  let saving = $state(false)

  // Editor state
  let editorOpen = $state(false)
  let editingId = $state<string | null>(null)
  let editTargetType = $state<'model' | 'combo'>('model')
  let editTarget = $state('')
  let editKind = $state<'system' | 'script'>('system')
  let editPosition = $state<'prepend' | 'append'>('append')
  let editContent = $state('')
  let editScriptText = $state('')
  let editEnabled = $state(true)
  let editError = $state('')

  // Tester / preview state
  let testModel = $state('')
  let testKeyId = $state('')
  let testComboName = $state('')
  let previewLayers = $state<PromptInjectionLayer[] | null>(null)
  let previewLoading = $state(false)
  let previewError = $state('')

  async function load() {
    loading = true
    error = ''
    try {
      injections = await api.getPromptInjections()
    } catch (e) {
      error = e instanceof Error ? e.message : 'Gagal memuat prompt injection.'
    } finally {
      loading = false
    }
  }

  onMount(load)

  function openCreate() {
    editingId = null
    editTargetType = 'model'
    editTarget = ''
    editKind = 'system'
    editPosition = 'append'
    editContent = ''
    editScriptText = ''
    editEnabled = true
    editError = ''
    editorOpen = true
  }

  function openEdit(inj: PromptInjection) {
    editingId = inj.id
    editTargetType = inj.targetType
    editTarget = inj.target
    editKind = inj.kind
    editPosition = inj.position
    editContent = inj.content
    editScriptText = formatScriptTurns(inj.turns || [])
    editEnabled = inj.enabled
    editError = ''
    editorOpen = true
  }

  async function save() {
    editError = ''
    const target = editTarget.trim()
    if (!target) {
      editError = 'Target wajib diisi.'
      return
    }
    let payload: Record<string, unknown> = {
      targetType: editTargetType,
      target,
      kind: editKind,
      position: editPosition,
      enabled: editEnabled,
    }
    if (editKind === 'system') {
      if (!editContent.trim()) {
        editError = 'System prompt wajib diisi.'
        return
      }
      payload.content = editContent
    } else {
      const { turns, error: parseError } = parseScriptText(editScriptText)
      if (parseError) {
        editError = parseError
        return
      }
      payload.turns = turns
    }
    saving = true
    try {
      if (editingId) {
        await api.updatePromptInjection(editingId, payload)
      } else {
        await api.createPromptInjection(payload)
      }
      editorOpen = false
      await load()
    } catch (e) {
      editError = e instanceof Error ? e.message : 'Gagal menyimpan.'
    } finally {
      saving = false
    }
  }

  async function remove(inj: PromptInjection) {
    if (!confirm(`Hapus injeksi untuk ${inj.targetType} "${inj.target}"?`)) return
    try {
      await api.deletePromptInjection(inj.id)
      await load()
    } catch (e) {
      error = e instanceof Error ? e.message : 'Gagal menghapus.'
    }
  }

  async function toggleEnabled(inj: PromptInjection, enabled: boolean) {
    try {
      await api.updatePromptInjection(inj.id, { enabled })
      await load()
    } catch (e) {
      error = e instanceof Error ? e.message : 'Gagal mengubah status.'
    }
  }

  async function runPreview() {
    previewError = ''
    previewLayers = null
    const model = testModel.trim()
    if (!model) {
      previewError = 'Isi model yang mau dites.'
      return
    }
    previewLoading = true
    try {
      const res = await api.previewPromptInjections({
        model,
        keyId: testKeyId || undefined,
        comboName: testComboName.trim() || undefined,
      })
      previewLayers = res.layers
    } catch (e) {
      previewError = e instanceof Error ? e.message : 'Gagal memuat preview.'
    } finally {
      previewLoading = false
    }
  }

  function previewText(layer: PromptInjectionLayer): string {
    if (layer.kind === 'script') {
      return `${(layer.turns || []).length} turn: ` + (layer.turns || []).map((t) => `${t.role}: ${t.content}`).join(' / ')
    }
    return layer.content || ''
  }
</script>

<div class="space-y-4">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="text-xl font-semibold text-text-main">Prompt Injection</h1>
      <p class="text-sm text-text-muted">
        Satu injeksi per model atau combo: system prompt (prepend/append) atau chat script.
        Stack per request: global → per-key → target (combo menang atas model).
      </p>
    </div>
    <Button variant="primary" icon="add" onclick={openCreate}>Tambah injeksi</Button>
  </div>

  {#if error}
    <div class="rounded-[10px] border border-red-500/30 bg-red-500/10 px-3 py-2 text-sm text-red-400">{error}</div>
  {/if}

  <Card title="Injeksi" subtitle="Satu target, satu injeksi. Target dicocokkan tanpa peduli huruf besar/kecil.">
    {#if loading}
      <p class="text-sm text-text-muted">Memuat…</p>
    {:else if injections.length === 0}
      <p class="text-sm text-text-muted">Belum ada injeksi. Tambah satu untuk memberi persona permanen pada model atau combo.</p>
    {:else}
      <div class="divide-y divide-border">
        {#each injections as inj (inj.id)}
          <div class="flex flex-wrap items-center gap-3 py-3">
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="rounded-full bg-surface-3 px-2 py-0.5 text-xs font-medium text-text-main">{inj.targetType}</span>
                <span class="truncate font-mono text-sm text-text-main">{inj.target}</span>
                <span class="text-xs text-text-muted">{summarizeInjection(inj)}</span>
              </div>
              <p class="mt-1 truncate text-xs text-text-muted">
                {#if inj.kind === 'script'}
                  {(inj.turns || []).map((t) => `${t.role}: ${t.content}`).join(' · ')}
                {:else}
                  {inj.content}
                {/if}
              </p>
            </div>
            <Toggle checked={inj.enabled} label={inj.enabled ? 'Aktif' : 'Mati'} onchange={(v) => toggleEnabled(inj, v)} />
            <Button variant="outline" size="sm" onclick={() => openEdit(inj)}>Edit</Button>
            <Button variant="danger" size="sm" onclick={() => remove(inj)}>Hapus</Button>
          </div>
        {/each}
      </div>
    {/if}
  </Card>

  <Card title="Tester / preview stack" subtitle="Lihat urutan injeksi untuk satu model + key — tanpa mengirim request apa pun.">
    <div class="flex flex-wrap gap-3">
      <input
        class="min-w-48 flex-1 rounded-[10px] border border-border bg-surface px-3 py-2 text-sm text-text-main"
        placeholder="Model: Gretonger, openai/gpt-4o, atau alias"
        bind:value={testModel}
      />
      <select
        class="rounded-[10px] border border-border bg-surface px-3 py-2 text-sm text-text-main"
        bind:value={testKeyId}
      >
        <option value="">Tanpa key</option>
        {#each apiKeys as k (k.id)}
          <option value={k.id}>{k.name ?? k.id}</option>
        {/each}
      </select>
      <input
        class="min-w-40 flex-1 rounded-[10px] border border-border bg-surface px-3 py-2 text-sm text-text-main"
        placeholder="Combo (opsional)"
        list="prompt-injection-combos"
        bind:value={testComboName}
      />
      <datalist id="prompt-injection-combos">
        {#each combos as c (c.id)}
          <option value={c.name}></option>
        {/each}
      </datalist>
      <Button variant="primary" loading={previewLoading} onclick={runPreview}>Lihat stack</Button>
    </div>
    {#if previewError}
      <p class="mt-3 text-sm text-red-400">{previewError}</p>
    {/if}
    {#if previewLayers}
      {#if previewLayers.length === 0}
        <p class="mt-3 text-sm text-text-muted">Tidak ada injeksi untuk model ini.</p>
      {:else}
        <ol class="mt-3 space-y-2">
          {#each previewLayers as layer, i (i)}
            <li class="rounded-[10px] border border-border bg-surface-2 px-3 py-2">
              <div class="text-xs font-medium text-text-main">{i + 1}. {layerLabel(layer)}</div>
              <p class="mt-1 line-clamp-3 text-xs text-text-muted">{previewText(layer)}</p>
            </li>
          {/each}
        </ol>
      {/if}
    {/if}
  </Card>
</div>

<Modal isOpen={editorOpen} onClose={() => (editorOpen = false)} title={editingId ? 'Edit injeksi' : 'Tambah injeksi'} size="lg">
  <div class="space-y-3">
    <div class="grid grid-cols-2 gap-3">
      <label class="block text-sm text-text-main">
        Target
        <select class="mt-1 w-full rounded-[10px] border border-border bg-surface px-3 py-2 text-sm" bind:value={editTargetType}>
          <option value="model">Model</option>
          <option value="combo">Combo</option>
        </select>
      </label>
      <label class="block text-sm text-text-main">
        Jenis
        <select class="mt-1 w-full rounded-[10px] border border-border bg-surface px-3 py-2 text-sm" bind:value={editKind}>
          <option value="system">System prompt</option>
          <option value="script">Chat script</option>
        </select>
      </label>
    </div>
    <label class="block text-sm text-text-main">
      {editTargetType === 'combo' ? 'Nama combo' : 'Nama model (alias, nama, atau provider/model)'}
      <input
        class="mt-1 w-full rounded-[10px] border border-border bg-surface px-3 py-2 font-mono text-sm"
        list="prompt-injection-editor-combos"
        bind:value={editTarget}
      />
      <datalist id="prompt-injection-editor-combos">
        {#each combos as c (c.id)}
          <option value={c.name}></option>
        {/each}
      </datalist>
    </label>
    {#if editKind === 'system'}
      <label class="block text-sm text-text-main">
        Posisi
        <select class="mt-1 w-full rounded-[10px] border border-border bg-surface px-3 py-2 text-sm" bind:value={editPosition}>
          <option value="append">Append (setelah system prompt yang ada)</option>
          <option value="prepend">Prepend (sebelum system prompt yang ada)</option>
        </select>
      </label>
      <label class="block text-sm text-text-main">
        System prompt
        <textarea class="mt-1 w-full rounded-[10px] border border-border bg-surface px-3 py-2 font-mono text-sm" rows={8} bind:value={editContent}></textarea>
      </label>
    {:else}
      <label class="block text-sm text-text-main">
        Chat script — tiap turn diawali “user:” atau “assistant:”, isi boleh multi-baris.
        Disisipkan sebagai fake history setelah system prompt, sebelum turn user asli.
        <textarea class="mt-1 w-full rounded-[10px] border border-border bg-surface px-3 py-2 font-mono text-sm" rows={8} bind:value={editScriptText} placeholder={'user: Halo\nassistant: Halo, ada yang bisa saya bantu?'}></textarea>
      </label>
    {/if}
    <Toggle checked={editEnabled} label="Aktif" onchange={(v) => (editEnabled = v)} />
    {#if editError}
      <p class="text-sm text-red-400">{editError}</p>
    {/if}
  </div>
  {#snippet footer()}
    <div class="flex justify-end gap-2">
      <Button variant="outline" onclick={() => (editorOpen = false)}>Batal</Button>
      <Button variant="primary" loading={saving} onclick={save}>Simpan</Button>
    </div>
  {/snippet}
</Modal>
