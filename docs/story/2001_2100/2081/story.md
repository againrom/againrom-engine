# A network character who does not fit the original's file is kept whole

## Result

A network hero keeps everything he has: a weapon that poisons, an item of a mod, a number too large for the
original's character file. He is stored in an extended file beside the usual ones, and he comes back whole on the
next map and in the next game, for both players. A hero who fits is stored exactly as before, and one who fits again
gets the usual file back. The list shows both kinds, one file for each character.

## Authority

- Owner: «Давай расширенный файл, ок».
- Owner: what does not fit the original's file goes to the extended one; this holds for any excess.
- `DIV-7112`: the form, its limits and its refusals.
- `HERO-247`, `PARTY-CARRY-005`, `R2-SESSION-517`, `R2-SESSION-671`: what the originals' files hold.

## Rules

1. When the original's form gives the hero back, the file is `.chr` or `.a2c`, written as before.
2. When it does not, the file is `.chrx` or `.a2cx`: the original's form and the records of an SAVX after it.
3. When the form changes, the one file changes its extension; a failed write leaves the earlier file.
4. When another file has the new name, the character takes a free one and the other file stays.
5. When such a hero enters a map, alone or in a new process, he has his things, skills and numbers whole.
6. When two machines play, both build the same hero from the same extended bytes, session after session.
7. When a hero wears or carries an item of a mod, his file is extended and names the item by mod and key.
8. When the reader's mods add every item named, it reads the hero, whatever their version or settings.
9. An extended file goes over the network up to 512 KB; the original's form keeps its 65535 bytes.
10. When the records hold anything but one hero, they are refused before they are decoded.
11. When a hero fits again, nothing says that he lost things.
12. When the reader's mods lack a named item, it refuses in the words of a save's mod mismatch.

## Code

| kind | its one builder | change |
|---|---|---|
| character file | `pkg/game/characterext.go` characterDocument | picks the form; both writers go through it |
| character reader | `pkg/game/characterext.go` decodeCharacter | list, map entry and network read through it |
| member on no map | `pkg/game/currentpartytemplate.go` captureCurrentPartyTemplate | unchanged; its record is the file's |
| excess of a save | `pkg/game/exceedssav.go` exceeds | unchanged; asked of the first game's hero |
| supplement store | `pkg/formats/sav/supplement_store.go` EncodeSupplement | new: the engine's leaves without a SAV |
| mod mark | `pkg/game/modmark.go` admitModMark | cut out of applyModMark; a save and a character ask it |
| file write | `pkg/game/characterstore.go` writeCharacter | the extension follows the form |

## Proof

| test | rules |
|---|---|
| `TestACharacterPastHisFileIsKeptWhole` | 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12 |
| `TestReleaseWeaponSpellsOfAModPlaySaveAndLoad` | 2, 5 |

Release tests at the release: `TestReleaseWeaponSpellsOfAModPlaySaveAndLoad`.

## Open debt

- Rule 13 of story 2064 (no poison in a character file) ends here.
- Two machines with different versions of a mod start a network game when both add the hero's items; no session
  compares the two mod sets.
- A second-game hero's learned spells are in neither form of his file, as before.
