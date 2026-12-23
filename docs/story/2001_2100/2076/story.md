# A kind of mod data is one row, from its reader to its writer

## Result

A mod's buildings, objects, creatures and speakers are read, checked, joined with other mods and written back by one
body of code. Each of the four is a list of its keys. A mod that was read is still read, a mod that was refused is
still refused, and the editor writes the same files. A wrong value in one of the four files is now refused in the
words the other mod files use, and a number out of range is named with its bounds.

## Authority

- Owner: a kind the engine builds more than once has one builder, and a new instance is added as data.

## Rules

1. When a file of the four kinds is read, the key names, their bounds and the line of a refusal stay as they were.
2. When a file is written, a row left alone keeps its bytes and comments, and a new row has its keys in the same order.
3. When two mods set one key of a row, the later by load order wins, and a row switched off keeps its place.
4. A new kind of row is one list of keys; the reader, the refusals, the merge and the writer need no new code.
5. When a value cannot be written, the refusal names the row's table, its first two keys and the key of the value.
6. When a file of the four kinds is refused as it is read, the refusal has a text in English and in Russian.

## Code

| kind | its one builder | change |
|---|---|---|
| mod row kind | `pkg/mod/rowkind.go` rowKind | structures, objects, creatures and speakers are its values |
| pairs of a written row | `pkg/mod/rowkind.go` sourceRowsOf, rowPairs | in place of the loops of eleven more writers |
| write shell of a row file | `pkg/mod/missionwrite.go` writeRowFile | owns the text of a failed read back |
| table reader of a file | `pkg/mod/rowtables.go` rowTables | unchanged; the row kind reads through it |
| editor draft of a kind | `pkg/mod/draftkinds.go` DataKind.draft | unchanged; the row kind names what leaves |

## Proof

| test | rules |
|---|---|
| `TestANewRowKindIsData` | 1, 2, 3, 4, 5 |
| `TestRowKindsWriteTheirKeysInOrder` | 2 |
| `TestObjectRowsMergeWriteAndRefuse` | 1, 2, 3 |
| `TestSpeakersWriterKeepsOffRowsAndRenames` | 2 |
| `TestSpeakerNumberBand` | 1 |
| `TestShippedTablesLackNoID`, `TestEveryUsedIDIsInTheEnglishTable` | 6 |

Release tests at the release: none.

## Open debt

- No Russian words yet: a merged record that lacks a name, picture, footprint, sheet, face or stats, and an unreadable
  file beside a creature's sheet, are refused in English. Only a speaker with no picture and no unit has both languages.
- A reader of their own, twelve kinds: items, characters, companions, body sheets, weapon bodies, dolls, globals,
  documents, screens, settings, spells, terrain.
- Pairs built by their own code: missions, towns, dialogues, the strings files and `mod.toml`; the shell is shared.
