# The map editor refuses a message text that does not fit the game's message box

## Result

In the message window each part body shows how much of the game's message box it fills, as lines used of lines shown.
Apply refuses a body that needs more lines than the box shows, names the part and both numbers, writes nothing and
leaves the text in the field. The first and the second game take the same measure; the box's font is the install's own.

## Authority

- Owner: «Ограничение символов» on the card `q-message-fit`: the editor refuses a text that does not fit.
- DLG-WRAP-009: the window shows at most `min(height / pitch, line count)` lines; its control scrolls by key only and
  no shipped block wraps to more than 7 lines.
- DLG-RECT-037: the text rectangle is 300 px wide with the speaker's pane and 380 px without.
- DIV-5477: no second-game claim covers the message box; the engine's box decides for both games.

## Rules

1. A part body's count is the wrapped lines the dialogue layout lays out for it, with the lines the layout draws.
2. A message that names a speaker is measured in the box with the pane, any other in the box without it.
3. Apply refuses a part whose lines exceed the lines drawn, naming its number and both counts, and writes nothing.
4. A body that fits is written as before.
5. A hero cell's body is measured as any part body is.
6. A part left as stored is not refused again, so a shipped map with a long part stays editable.
7. The second game takes the same measure through the same builder.

## Code

| kind | its one builder | change |
|---|---|---|
| message box layout and line breaking | `pkg/ui/notice.go` AuthoredDialogueLayout, noticeBodyLines | none |
| the measure of a text in a layout | `pkg/ui/noticepage.go` DialogueFit | DialogueClip calls it |
| the editor's measure | `pkg/ui/noticepage.go` MessageBoxFit | new, over the two above |
| part fields and Apply refusal | `pkg/game/mapmessagepages.go` MessageFit, SetMessageParts | refuses a long part |
| refusal message | `pkg/game/mapmessagepages.go` SetMessageParts, the editor note path | new word |

## Proof

| test | rules |
|---|---|
| `TestMessagePartLongerThanTheBoxIsRefused` | 3, 4, 7 |
| `TestMessageFitCountsTheBoxLines` | 1, 2 |
| `TestHeroCellBodyIsMeasuredAsAPartIs` | 3, 5 |
| `TestStoredLongPartDoesNotBlockEditingAnother` | 6 |
| `TestMessageWindowShowsHowMuchOfTheBoxEachPartFills` | 1 |

Release tests at the release: none.

## Open debt

- The count is in lines, not characters; the owner's card said characters (owner question in the review report).
