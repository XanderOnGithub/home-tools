<!--
  Give a server its own name in Home Tools ("Summer SMP" instead of the
  ZimaOS app's "minecraft-paper"). Only Home Tools' name changes: the
  container, the ZimaOS app and the game keep theirs, so nothing restarts
  and the server keeps running for anyone playing.
-->
<script lang="ts">
  import { ApiError } from '@home-tools/ui/api'
  import { toast } from '@home-tools/ui/toast'
  import type { Server } from '@/features/servers'
  import { renameServer } from '@/features/minecraft'

  let { server, onrenamed }: { server: Server; onrenamed: (s: Server) => void } = $props()

  let dialog = $state<HTMLDialogElement>()
  let name = $state('')
  let working = $state(false)
  let error = $state<string | null>(null)
  let opener: HTMLElement | null = null

  let trimmed = $derived(name.trim().replace(/\s+/g, ' '))
  let ok = $derived(trimmed.length > 0 && trimmed.length <= 40 && trimmed !== server.name)

  export function open() {
    name = server.name
    error = null
    opener = document.activeElement as HTMLElement | null
    dialog?.showModal()
  }

  async function save(event: SubmitEvent) {
    event.preventDefault()
    if (!ok || working) return
    working = true
    error = null
    try {
      const updated = await renameServer(server.id, trimmed)
      dialog?.close()
      onrenamed(updated)
      toast(`Renamed to ${updated.name}`)
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Something went wrong.'
    } finally {
      working = false
    }
  }
</script>

<dialog bind:this={dialog} class="dialog rename" aria-labelledby="rename-title" onclose={() => opener?.focus()}>
  <form onsubmit={save}>
    <h2 id="rename-title">Rename server</h2>
    <p>How it's shown in Home Tools and by the Discord bot. The server keeps running.</p>
    <!-- svelte-ignore a11y_autofocus -->
    <input type="text" aria-label="Server name" bind:value={name} maxlength="40" autocomplete="off" autofocus />
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <div class="actions">
      <button type="button" class="btn btn-secondary" onclick={() => dialog?.close()}>Cancel</button>
      <button type="submit" class="btn btn-primary" disabled={!ok || working} aria-busy={working}>{working ? 'Saving…' : 'Save'}</button>
    </div>
  </form>
</dialog>

<style>
  .rename {
    width: min(26rem, calc(100vw - 2 * var(--space-4)));
    padding: var(--space-5);
  }

  form {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }

  h2 {
    font-size: var(--text-lg);
  }

  p {
    margin: 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .error {
    color: var(--color-danger-text);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-2);
    margin-top: var(--space-2);
  }
</style>
