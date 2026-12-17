# One builder for the per-campaign mod stores

## Result

The mod globals and the mod document registers are kept, marked in the SAV mod mark, read back, restored at a mission
entry and carried at a won mission by one builder. Nothing changes for a player: SAV and SAVX bytes are the same.

## Authority

- Owner: the architecture audit row 3 (`pipeline/reviews/arch-audit-977ce051.md`): one builder for the mod stores;
  the next per-mod state is a value of it, not a third copy.

## Rules

1. A mod's list replaces its entry whole, the old store is never edited, and an empty kept list changes nothing.
2. The mod mark writes an empty store as nothing and reads the lists back; a bad key, length, id or entry is refused.
3. A won mission's World gives its mod's values to the town; the restore points put the Snapshot's store back.

## Code

| kind | its one builder | change |
|---|---|---|
| per-campaign mod store | `modStore` and `modKind` in `pkg/game/modstore.go` | `with`, `mark`, `unmark`, `restore`, `carry`, `storeOf` once |
| mod globals | `globalKind` in `pkg/game/modglobals.go` | data: keep, mark entry, read-back check, field, World source |
| mod document registers | `registerKind` in `pkg/game/modregisters.go` | the same data; `registersHoldState` stays its keep rule |
| carriers | `pkg/game/worldcarriers.go` | rows name `globalKind.restore`/`carry` and `registerKind.restore`/`carry` |

## Proof

| test | rules |
|---|---|
| existing mod globals, registers, mark and carrier tests | 1, 2, 3 |
| `TestModStoresShareOneBuilder` | the one builder |

Release tests at the release: none.

## Open debt

- The `DOC1` wrapper in `pkg/sim` and the mod mark's two field names (`globals`, `documents`) stay per kind; the
  names are SAV bytes.
- `modReportStore` (`pkg/game/modreports.go`) is a state machine, not a map of lists, and stays outside this row.
