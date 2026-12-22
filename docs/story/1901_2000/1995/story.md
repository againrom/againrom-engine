# Map editor prompts act from their spec row

## Result

Nothing changes for an author. The editor's prompts with their own popup (leave, notice, test party, new map mode,
area trigger and shared, to group, group warning, script form, player delete, copy layers, picture crop) now say
what they show, what a press does and what Enter does in one row each, and a new prompt adds a row.

## Authority

- Owner: the architecture audit row 9, «Делай не спрашивай»: one builder per kind.

## Rules

1. A prompt with its own popup is one row of `promptTable`: spec, press, accept.
2. The press, key and spec paths look the row up and hold no arm for one such prompt.
3. Field, path and list prompts keep their shared handling, unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| editor prompt with its own popup | `promptTable` in `pkg/ui/mapeditorprompts.go` | the twelve rows; the arms in `mapeditorwindow.go` and `mapeditorkeys.go` are gone |

## Proof

| test | rules |
|---|---|
| `TestEditorPromptsAreRowsNotArms` | 1, 2 |
| the existing `pkg/ui` map editor prompt tests | 3 |

Release tests at the release: none.

## Open debt

- The field prompts (`promptField`, `promptWorkspace`, `promptItemRecipe`, `promptModChoice`) still take the shared
  list and field handling by kind; moving them to rows would be a separate story.
