<!--
  Kick or ban someone, with an optional reason the player sees when they're
  thrown out. Same dialog look as ConfirmDialog; the reason is one line, at
  most 100 characters (the server checks too). Banning is red: it lasts
  until someone unbans them.

    <ReasonDialog bind:this={dialog} onconfirm={(reason) => …} />
    dialog.open('ban', 'Steve')
-->
<script lang="ts">
  let { onconfirm }: { onconfirm: (kind: 'kick' | 'ban', player: string, reason: string) => void } = $props()

  let dialog = $state<HTMLDialogElement>()
  let kind = $state<'kick' | 'ban'>('kick')
  let player = $state('')
  let reason = $state('')
  let opener: HTMLElement | null = null

  export function open(k: 'kick' | 'ban', name: string) {
    kind = k
    player = name
    reason = ''
    opener = document.activeElement as HTMLElement | null
    dialog?.showModal()
  }

  function submit(event: SubmitEvent) {
    event.preventDefault()
    dialog?.close()
    onconfirm(kind, player, reason.trim())
  }
</script>

<dialog bind:this={dialog} class="dialog reason" aria-labelledby="reason-title" onclose={() => opener?.focus()}>
  <form onsubmit={submit}>
    <h2 id="reason-title">{kind === 'ban' ? `Ban ${player}?` : `Kick ${player}?`}</h2>
    <p>
      {kind === 'ban'
        ? `${player} is thrown out and can't come back until someone unbans them.`
        : `${player} is thrown out of the game. They can join again right away.`}
    </p>
    <label class="field">
      <span>Reason <span class="muted">(optional, they'll see it)</span></span>
      <input type="text" bind:value={reason} maxlength="100" autocomplete="off" placeholder={kind === 'ban' ? 'Griefing' : 'Time for dinner'} />
    </label>
    <div class="actions">
      <button type="button" class="btn btn-secondary" onclick={() => dialog?.close()}>Cancel</button>
      <button type="submit" class="btn {kind === 'ban' ? 'btn-danger' : 'btn-primary'}">{kind === 'ban' ? 'Ban' : 'Kick'}</button>
    </div>
  </form>
</dialog>

<style>
  .reason {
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

  .field {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
  }

  .muted {
    color: var(--color-text-muted);
    font-weight: var(--weight-normal);
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: var(--space-2);
    margin-top: var(--space-2);
  }
</style>
