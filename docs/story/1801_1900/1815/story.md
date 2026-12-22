# The second-game map editor gains what its data already allow

## Result

On a second-game map the Add palette now offers a message, which writes a new event section into the mission text and
a send-event action that names it. A record's fields and its move apply as one edit that one undo reverts. A placement
the map refuses is refused before the drop, and a new record can take several values at once. Each record keeps its
own key while other records change, and a save says what it did not write.

## Authority

- Owner: «я не вижу паритета», then «запускай друг за другом»; card `q-editor13-order`: parity with the first-game
  editor first.
- R2-ENGINE-1341, R2-ENGINE-049 and R2-ENGINE-050: the border ring and the event sections of a mission text.

## Rules

1. The Add palette of a second-game map lists a message; adding one writes `event<N>` into the mission text.
2. A field edit and a move of one record in its window is one history step.
3. A structure cell within 8 cells of the edge is refused by the check and the preview before the drop.
4. A new record with several values sets the extra values as fields after its add call.
5. A record's key survives the edit of another record, on a 1300 and a 1600 map.
6. Area copy and the ring rule stay off on the second game until their questions are answered.

## Code

| kind | its one builder | change |
|---|---|---|
| editor row of a format | `editRows` in `pkg/game/mapeditrow.go` | second row: two flags, four seams |
| Add palette | `editorTables.addKinds` | message added to the second table |
| message store | `messageStore` | unchanged; the second row's store is used |
| record field set, placement check | `SetObject`, `CheckObjectCell`, `PreviewPlacement` | seams listed in the row |

## Proof

| test | rules |
|---|---|
| `TestSecondMapAddsAMessageThroughTheEventText` | 1 |
| `TestSecondMapRecordWindowPlacementAndSaveSeams` | 2, 3 |
| `TestSecondMapNewRecordTakesManyValues` | 4 |
| `TestSecondMapRecordKeysHoldAcrossEdits` | 5 |
| `TestEditRowsHoldBothFormats` | 6 |

Release tests at the release: none.

## Open debt

- Area copy: the area paste writes object bytes and heights inside the edge band, which the object rule of the second
  game forbids; the research question is in the review report.
- Ring rule: whether the second game refuses a placement in the ring is not stated; the row stays off.
