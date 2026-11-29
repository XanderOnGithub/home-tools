<!--
  Removing a server Home Tools created (decision #66): a quiet section at
  the bottom of its page, and a dialog that asks for the server's name
  typed out (the server checks it too). Its files stay on the server
  unless "Also delete its world and files" is ticked, which can't be
  undone, so the button says so. The server is archived, not forgotten
  (#16): history that names it keeps working.
-->
<script lang="ts">
  import { ApiError } from '@home-tools/ui/api'
  import { router } from '@home-tools/ui/router'
  import { toast } from '@home-tools/ui/toast'
  import { removeServer } from '@/features/new-server'
  import { liveServers } from '@/features/servers/live-servers'
  import type { Server } from '@/features/servers'

  let { server }: { server: Server } = $props()

  const live = liveServers()
  let dialog = $state<HTMLDialogElement>()
  let typed = $state('')
  let deleteFiles = $state(false)
  let working = $state(false)
  let error = $state<string | null>(null)
  let matches = $derived(typed === server.name)

  function open() {
    typed = ''
    deleteFiles = false
    error = null
    dialog?.showModal()
  }

  async function remove(event: SubmitEvent) {
    event.preventDefault()
    if (!matches || working) return
    working = true
    error = null
    try {
      await removeServer(server.id, typed, deleteFiles)
      dialog?.close()
      toast(`Removed ${server.name}`)
      await live.load()
      router.navigate('/')
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Something went wrong.'
    } finally {
      working = false
    }
  }
</script>

<section class="remove" aria-labelledby="remove-title">
  <div>
    <h2 id="remove-title">Remove server</h2>
    <p>Takes it off ZimaOS and Home Tools. Its world stays on the server unless you choose otherwise.</p>
  </div>
  <button type="button" class="btn btn-secondary danger" onclick={open}>Remove…</button>
</section>

<dialog bind:this={dialog} class="dialog confirm" aria-labelledby="remove-dialog-title">
  <form onsubmit={remove}>
    <h2 id="remove-dialog-title">Remove {server.name}?</h2>
    <p>It stops, and its ZimaOS app is removed. Type <strong>{server.name}</strong> to confirm.</p>
    <input type="text" aria-label="Server name" autocomplete="off" bind:value={typed} />
    <label class="check">
      <input type="checkbox" bind:checked={deleteFiles} />
      <span>Also delete its world and files. This can't be undone.</span>
    </label>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <div class="actions">
      <button type="button" class="btn btn-secondary" onclick={() => dialog?.close()}>Cancel</button>
      <button type="submit" class="btn btn-danger" disabled={!matches || working} aria-busy={working}>
        {working ? 'Removing…' : deleteFiles ? 'Remove and delete files' : 'Remove'}
      </button>
    </div>
  </form>
</dialog>

<style>
  .remove {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3) var(--space-6);
    margin-top: var(--space-7);
    padding-top: var(--space-5);
    border-top: 1px solid var(--color-border);
  }

  h2 {
    margin: 0 0 var(--space-1);
    font-size: var(--text-base);
  }

  p {
    margin: 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .danger {
    color: var(--color-danger-text);
  }

  .confirm {
    width: min(28rem, calc(100vw - 2rem));
    padding: var(--space-6);
  }

  form {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }

  .confirm h2 {
    font-size: var(--text-lg);
  }

  .confirm p {
    color: var(--color-text);
    font-size: var(--text-base);
  }

  .check {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
    font-size: var(--text-sm);
    cursor: pointer;
  }

  .check input {
    width: 1.1rem;
    height: 1.1rem;
    margin: 0.15em 0 0;
    accent-color: var(--color-danger);
  }

  .confirm .error {
    color: var(--color-danger-text);
    font-size: var(--text-sm);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-3);
  }
</style>
