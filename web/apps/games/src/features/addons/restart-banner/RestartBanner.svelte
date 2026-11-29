<!--
  "Saved. Applies when the server restarts": shown after Home Tools
  changed a server's files while it runs. Restarting stays a separate,
  confirmed step (it disconnects everyone), never automatic.
-->
<script lang="ts">
  import { ConfirmDialog } from '@home-tools/ui/components/confirm-dialog'
  import { toast } from '@home-tools/ui/toast'
  import { runAction, type Server } from '@/features/servers'
  import { liveServers } from '@/features/servers/live-servers'

  let { server, onrestarted }: { server: Server; onrestarted?: () => void } = $props()

  const live = liveServers()
  let confirm = $state<ReturnType<typeof ConfirmDialog>>()
  let busy = $state(false)
  let online = $derived(server.players?.online ?? 0)

  async function restart() {
    busy = true
    try {
      live.update(await runAction(server.id, 'restart'))
      toast(`${server.name} restarted with the changes`)
      onrestarted?.()
    } catch (err) {
      toast.error(`Couldn't restart ${server.name}: ${(err as Error).message}`)
    } finally {
      busy = false
    }
  }
</script>

<div class="banner" role="status">
  <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 11a8 8 0 1 0-2.3 5.7 M20 4v7h-7" /></svg>
  <p>
    <strong>Saved.</strong>
    Changes apply when {server.name} restarts{online ? `; ${online} ${online === 1 ? 'person is' : 'people are'} playing right now` : ''}.
  </p>
  <button type="button" class="btn btn-secondary btn-sm" disabled={busy || !!server.busy} aria-busy={busy} onclick={() => confirm?.open()}>
    {busy ? 'Restarting…' : 'Restart now'}
  </button>
</div>

<ConfirmDialog
  bind:this={confirm}
  title="Restart {server.name}?"
  message="Anyone playing is disconnected. The world is saved first, which can take up to a minute."
  cancelLabel="Later"
  confirmLabel="Restart"
  onconfirm={restart}
/>

<style>
  .banner {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-3) var(--space-4);
    margin-bottom: var(--space-4);
    border-radius: var(--radius-lg);
    background: var(--color-accent-subtle);
  }

  svg {
    flex: none;
    width: 1.25rem;
    height: 1.25rem;
    fill: none;
    stroke: var(--color-accent-text);
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  p {
    flex: 1;
    min-width: 12rem;
    margin: 0;
    font-size: var(--text-sm);
  }
</style>
