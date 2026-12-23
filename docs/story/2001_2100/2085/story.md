# A person in a tavern or an inn asks and the player chooses the answer

## Result

A person in a tavern of the first game or an inn of the second can now ask a question, and the player picks an answer.
An answer can take the quest, leave it for later, change a variable that later missions read, or end the talk.
The town save keeps what was chosen. A mod's person in an inn can speak the mod's own dialogue, as one in a tavern does.
The map editor's dialogue window shows and edits these answers.

## Authority

- Owner rulings on dialogues and tavern quests; `DIV-6058` and `DIV-6108` state the talk and its speaker.
- `REG-SCN-064`, `R2-ENGINE-161`: the original's talk pairs and inn options hold no reply.
- `DIV-7123`, `DIV-7124`: the replies, the inn row's dialogue and a speaker over the install's text.

## Rules

1. When a page shows two or more replies, only a reply leaves it; Escape and a greyed reply do not.
2. When a reply of the talk takes the quest, the quest and the talk's companion come at that reply, not before.
3. When a reply changes a global, the missions, the offer rows and the replies read the new value.
4. When the town is saved, also in the tavern, and loaded, the globals and the quest are as the replies left them.
5. When a page offers the reply that takes the quest, the reward line closes it; else every page that can end the talk.
6. When an inn row names a dialogue, the inn plays it by the same replies as the tavern.
7. When a row names a speaker and no dialogue, the install's text plays and the speaker's face stands for the row's NPC.
8. When the dialogue window shows such a talk, it edits each reply's quest, conditions and changes to globals.

## Code

| kind | its one builder | change |
|---|---|---|
| dialogue file | `pkg/mod/dialogue.go` ParseDialogue, WriteDialogue | reply keys take, set and offer conditions |
| offer row | `pkg/mod/towns.go` offerTables | the inn table takes talk and speaker |
| replies of a page | `pkg/game/dialoguereplies.go` pageReplies | shared by the map and the town talk |
| town talk window | `pkg/ui/towntalk.go` TownTalk | shows reply rows |
| reply input | `pkg/ui/dialoguereplies.go` stepDialogueReplies | steps a map notice or a town talk |
| campaign adapter | `pkg/game/towncampaign.go` | names the talk row and the offer state |
| editor reply rows | `pkg/ui/mapeditordialogue.go` spliceReply | second description, `talkreply.json` |

## Proof

| test | rules |
|---|---|
| `TestATownTalkWithRepliesGivesTheMissionAtItsReply` | 1, 2, 3, 4, 5, 6 |
| `TestDialogueEndsAreThePagesThatCanCloseTheTalk` | 5 (the pages that can end a talk) |
| `TestATownTalkReplyIsEditedInTheDialogueWindow` | 8 |
| `TestATavernRowSpeaksThroughAModSpeaker` | 7 (the face in a dialogue; over an install text it is read in code) |

Release tests at the release: none.

## Open debt

- A speaker over an install text and the inn row's talk fields on the Towns page have no test of their own.
- The second game's companion at the reply, the chosen seat after a reply hides a person, and a mission's new number
  in the replies' `won` conditions have no test.
- A mod speaker's figure at the inn's seat waits for an owner decision (`DIV-7124`).
