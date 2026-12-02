// Tool tags (@games, @discord, @fitness): a tag narrows the chat to that
// tool's actions, so the model picks the right one faster. Each tag is a
// home tool, so it shows that tool's mascot.
import { toolById, type Tool } from '@home-tools/ui/tools'

export type Tag = { id: string; tool: Tool; words: string[] }

/** The tags, in menu order; words are what typing after @ matches. */
export const TAGS: Tag[] = [
  { id: 'games', tool: toolById('games')!, words: ['games', 'servers', 'minecraft', 'valheim'] },
  { id: 'discord', tool: toolById('discord')!, words: ['discord', 'bot'] },
  { id: 'fitness', tool: toolById('fitness')!, words: ['fitness', 'workout', 'gym'] },
]

export const tagById = (id: string): Tag | undefined => TAGS.find((t) => t.id === id)

/** Tags whose words start with what was typed after @. */
export const matchTags = (typed: string): Tag[] =>
  TAGS.filter((t) => t.words.some((w) => w.startsWith(typed.toLowerCase())))
