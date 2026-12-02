<!--
  Chat (decision #74): pick a profile (shared with every tool, ADR 0007),
  then one page: the conversation. Nothing is saved; a reload starts a
  new chat. The profile gives the accent color and the blob on your
  messages.
-->
<script lang="ts">
  import { AppShell } from '@home-tools/ui/app-shell'
  import { ProfilePicker } from '@home-tools/ui/profiles/profile-picker'
  import { forgetProfile } from '@home-tools/ui/profiles/remembered'
  import type { Profile } from '@home-tools/ui/profiles/types'
  import { ChatPage } from '@/features/chat/chat-page'

  let profile = $state<Profile | null>(null)

  $effect(() => {
    if (profile) document.documentElement.dataset.accent = profile.color
    else delete document.documentElement.dataset.accent
  })

  function switchProfile() {
    forgetProfile()
    profile = null
  }
</script>

{#if !profile}
  <main>
    <ProfilePicker onselect={(p) => (profile = p)} title="Who's this?" />
  </main>
{:else}
  <AppShell tool="chat" links={[]} {profile} onswitch={switchProfile}>
    {#key profile.id}
      <ChatPage {profile} />
    {/key}
  </AppShell>
{/if}
