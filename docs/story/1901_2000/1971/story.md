# The mod editor edits document texts in a tall box and picks documents and items

## Result

In the Mod window, a document entry's text is edited in a tall multi-line box with a scroll bar,
and Enter starts a new line. The Documents field of a mission adjustment is a picker of the mod's
registers and entries with add and remove. Wear and Into the pack pick items as a sack does, storing
item-table names, and Add a picture entry opens the picture chooser. The campaign graph's mission
column uses the Missions page block, edits it as that page does, and scrolls to its last field.

## Authority

- Owner: «я посмотрел функционал модов Документы», the five points on document text, the campaign
  graph mission column, pickers and the picture entry.

## Rules

1. A document entry text is a right-wide multi-line box, eight lines high, with a scroll bar; Enter adds a line.
2. A document register name is trimmed; a document entry text saves with its line breaks and spaces unchanged.
3. The campaign graph shows the Missions page mission block to its last field and edits every field as that page does.
4. An adjustment Documents picker lists the mod's registers and entries; add and remove store the old text field's list.
5. Wear and pack pick items as a sack does; numbered rows replace or remove one, stored as item-table names.
6. Add a picture entry and the icon field open the PNG file chooser; no record is added without a picture.

## Code

| kind | its one builder | change |
|---|---|---|
| mod window field | `pkg/ui/mapeditor.go` InspectionField | TextLines adds fixed multi-line boxes |
| multi-line text widget | `pkg/ui/editorpopup.go` popupMultiline | fixed boxes scroll; their labels stand over them |
| multi-line input | `pkg/ui/mapeditormessage.go` multilineField | Enter adds a line in TextLines fields only |
| scrolled field column | `pkg/ui/mapeditordialogue.go` fieldsArea | the graph page scrolls its right column |
| document page | `pkg/game/mapeditormoddocuments.go` documentsFields | eight-line text, trimmed name, untrimmed text, PNG chooser |
| mission edit block | `pkg/game/mapeditormodfields.go` missionFields | Missions page and campaign graph share one builder and setters |
| adjust pickers | `pkg/game/mapeditormodrowtable.go` adjustDocumentFields, gearItemListFields | document and item pickers; item-table names stored, display names decoded |

## Proof

| test | rules |
|---|---|
| `TestModDocumentTextEditsMultilineAndSavesUnchanged` | 1, 2 |
| `TestAdjustDocumentsPickerWritesTheTextFieldsList` | 4, 5 |
| existing mod window, campaign graph and mod row tests | 3, 5, 6 |

Release tests at the release: none.

## Open debt

- none
