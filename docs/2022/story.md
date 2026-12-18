# The way back to town never refuses a save

## Result

A town save no longer stops with an invariant error when a hero's stats no longer match the
state the last mission left, or when that state is damaged; the save is written from the
hero's current stats and loads back.

The town record built for a party coming home from a mission no longer stops over a timed
potion, a hero first loaded from an original save, a wounded or fallen hero, a damaged
spellbook, a portrait the record cannot hold or a very large stack. What the record cannot
hold is named as engine debt. Saves that already worked keep their bytes. Both games.

## Authority

- Owner ruling: SAV is the only save format; every save point writes SAV; a field is written
  from the current state, then an evidence rule, then the loaded document, then a constructor
  value; a field with none of these is engine debt, never a refused save.
- DIV-6679 city Human basis; DIV-6680 city items (both amended); DIV-6688 spellbook;
  DIV-6689 portrait face; DIV-6690 retained city record lost at the mission return.

## Rules

1. When a hero's load no longer holds the hero's stats, or does not validate, the town save writes current stats.
2. When a returning actor is wounded, fallen, from a loaded save or off its derive, its Human writes current values.
3. When a returning member carries a timed potion, a retained Human or a damaged load, its items write.
4. When a stack passes the count width, it is written in several records; an empty stack writes none.
5. When a book does not validate, its known slots are written.
6. When a portrait face passes seven bits, the record writes the first face.

## Code

| kind | its one builder | change |
|---|---|---|
| town SAV document | `pkg/game/currentsave.go` currentCityDocument | the party is written without loads that are not current state |
| town SAV Human | `pkg/game/currentsave.go` applyCurrentCityHuman | invariant refusals removed; a history that does not validate is not written |
| current load test | `pkg/game/originalcity_current.go` currentCityLoad | one test of a current load, shared by currentCityHuman and the two adapters |
| return Human adapter | `pkg/game/missioncity.go` nativeMissionHuman | refusals removed; pools clamped; current combat values written |
| return items adapter | `pkg/game/missioncity.go` nativeMissionItems | refusals removed; the load is used only while it validates |
| city item records | `pkg/game/nativecityitems.go` nativeCityAttachItemsConstruct | stacks split at the count width; a book that does not validate writes its known slots |
| city Human record | `pkg/game/nativecityhuman.go` nativeCityApplyHumanState | a face past seven bits writes face 1 |

## Proof

| test | rules |
|---|---|
| `TestCurrentCityStaleHumanLoadSaves` | 1 |
| `TestTrainedCityMalformedCurrentInputIsAtomic` | 1 |
| `TestNativeMission1173MaintainedPoolsAndTypedLoad` | 2, 6 |
| `TestNativeMission1173CountedPackAndCurrentBook` | 3, 4, 5 |

Release tests at the release: `TestReleaseOriginalSaveWritesAGraftedCompanionsSourceSpellbook`,
`TestReleaseSecondTownSaveLossControls`. Byte comparison and census:
`review/story2022-town-return/notes.md`.

## Open debt

- A return whose party cannot be bound to the loaded document sets the whole retained record
  aside; the town save loses its loaded bytes for every member (DIV-6690).
- The town save still stops when a member's pack mirrors disagree (ordered stacks against
  carried items) or two packs share an item with different counts.
- Item construction from installed tables still stops on a corrupt install (no row, no
  operands, no Spells row for a known spell).
- The mission return's native branch has no production caller; its adapters are covered only
  by direct tests.
