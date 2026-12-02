# tools/chat: agent notes

The chat (decision #74). One rule above all: **the model only proposes.**
A tool with `Plan` returns an `Action` built from Go's own checked values;
it runs only from `POST /api/actions/{id}/confirm`. Never give a change
tool a `Read`, and never let the model's text reach a card.

- Adding a tool: one func in `tools_<area>.go` returning a `Tool`, listed
  in `Tools()`. Keep descriptions to one sentence and group actions into
  one tool with an `action` enum: every schema is in every prompt, and the
  1070 reads prompts at ~150 tokens/s.
- Reach other tools through `Internal.Call` (their HTTP API), not imports.
- Resolve names server-side (`findServer` → `matchServer`: ID or name, then
  the game if there's one of it, then words, "the Starport Minecraft
  server" → Starport; never a guess between two); errors list the real
  options so the model can retry.
- A reply that promises a card ("confirm with yes", "a prompt will
  appear") without a tool call is taken back (`reset` event) and the model
  is asked once more; a second miss is an error (`promisesCard`).
- Read results are clipped to 3000 characters; summarize in Go.
- Tests fake the model (`fakeModel`) and the other tools (`fakeTools`).
