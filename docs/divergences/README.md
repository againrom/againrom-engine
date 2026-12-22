# The divergence ledger

Every known mismatch between the implementation or the owner's intent and the
researched behaviour of the original is a row under `docs/divergences/`. A
mismatch may not live only in a story document, a code comment or chat history.

Optional or additive improvements belong in `docs/engine/QOL.md`. Such an
improvement also has a row here when it replaces original behaviour or changes
the default route.

## Where a row lies

A row lies in `docs/divergences/<state>/<game>/<file>.md`.

| State folder | The row's cells |
|---|---|
| `owner-accepted` | Status `ACCEPTED` and an owner directive (a dash, `None` or an empty cell is none) |
| `unknown` | Type `UNKNOWN` and Status `OPEN`: the original is not established, the build authored something |
| `accepted` | every other live row: known to differ and open to change |
| `closed.md` | Status `CLOSED` |

| Game folder | The row's subject |
|---|---|
| `rom1` | only the first game's behaviour |
| `rom2` | only the second game's behaviour |
| `base` | both games, or a surface of our own: mods, map editor, widget kit, starter, settings |

The file is the row's subject: `saves`, `magic`, `client` and so on. A subject
near the size ceiling is split in that folder alone, and the split file's name
starts with the subject's: `saves-city` beside `saves`.

A row whose Type, Status or Owner directive changes moves in the same commit to
the folder its cells now name, in the file of the same name or, where that
folder has none, of the same subject. It keeps its game. A row that becomes
`CLOSED` moves to `closed.md`. No other row is deleted. The folder states what
the headings "Divergences" and "Authored where research is silent" stated
before, so a file has one table, its rows in ID order.
`TestLedgerRowsUnique` names a row that lies in the wrong folder and the folder
it belongs to.

## Two truths, held separately

ROM1 truth is what research says the original does; againrom intent is what the
owner requires of this implementation. Where they diverge, the implementation
follows the owner and the divergence is recorded here. Authority for ROM1
truth: promoted claim > provisional research > inference > this code. Againrom
code and tests are never evidence of ROM1 behaviour.

## The row format

Every area file holds one table with the same nine columns, in this order:

| Column | Meaning |
|---|---|
| ID | `DIV-NNNN`, allocated once and never reissued, even if returned unused |
| Subsystem | free-text area / topic, informal, not a controlled vocabulary |
| Owner directive | the owner's own instruction, when one exists (`-` otherwise) |
| ROM1 behaviour (claims) | what research establishes, with claim ids; may state research is silent |
| Implemented behaviour | what this build actually does |
| Type | `UNKNOWN` (research absent or insufficient) &middot; `CONFLICT` (owner directive contradicts a promoted claim) &middot; `DEVIATION` (deliberate difference from ROM1, including the owner's own instruction) &middot; `HOTFIX` (temporary implementation; the commit row stays in `docs/archive/hotfix/LEDGER.md`) &middot; `FIDELITY-DEBT` (correct behaviour known, implemented otherwise for now) |
| Reason | why the row exists in that Type |
| Revisit condition | what would close or narrow the row |
| Status | `OPEN` (divergence stands) &middot; `ACCEPTED` (intentional, owner-ruled, no revisit planned) &middot; `CLOSED` (matches ROM1 truth or the claim was retracted) |

A row cites claims, never experiments: no cell names an `EXP-` id as authority.
`TestLedgerRowsCiteNoExperiment` refuses a row that does, except the rows
listed in `internal/divledger/testdata/experiment-citation-allowlist.txt`, a
list that only shrinks.

## Escaping

A cell writes a literal `|` as `\|`. A bare `|` shifts every cell to its right;
`internal/divledger` and `pipeline/check-div-claims.sh` refuse such a row.

## An UNKNOWN row's ROM1 cell goes stale silently

It states what research did not say on the day the row was written, and a
later experiment can publish exactly that fact without anything failing.
`pipeline/check-div-claims.sh` reports a row citing a claim that has since
carried a retraction. It cannot see the other half: a row whose cell asserts
silence that a brand-new, uncited claim has since broken. That half is read by
hand, area by area; `docs/story/1201_1300/1203/audit.md` is one such pass and names what it
checked and found.

## Finding a row

```
grep -rn "| DIV-<id> |" docs/divergences/
```

`go run ./cmd/divcensus` counts the rows by folder, Type and Status.
`bash scripts/divergence-area-counts.sh` prints each file's rows and bytes.

## Allocation

Ids are allocated in the brief that will use them and spent whether or not a
row arrives; a returned number is never reissued. The next free id comes from
`pipeline/next-div-id.sh`, which scans this folder,
`docs/archive/hotfix/LEDGER.md` and the floor in `pipeline/ALLOCATIONS.md`.

## File size ceiling

An area file may not pass 60000 bytes; `TestLedgerAreaFileSizeCeiling` fails
the build that does. The commit that would pass it splits the file by subject
and adds the new file to the table below.

## Files

`TestIndexListsEveryAreaFile` fails when this table and the directory differ.

| File |
|---|
| `docs/divergences/accepted/base/audio.md` |
| `docs/divergences/accepted/base/campaign-and-town.md` |
| `docs/divergences/accepted/base/client.md` |
| `docs/divergences/accepted/base/combat.md` |
| `docs/divergences/accepted/base/inventory.md` |
| `docs/divergences/accepted/base/magic.md` |
| `docs/divergences/accepted/base/map-editor-maps-and-units.md` |
| `docs/divergences/accepted/base/map-editor.md` |
| `docs/divergences/accepted/base/menus.md` |
| `docs/divergences/accepted/base/mods.md` |
| `docs/divergences/accepted/base/saves.md` |
| `docs/divergences/accepted/base/simulation.md` |
| `docs/divergences/accepted/rom1/audio.md` |
| `docs/divergences/accepted/rom1/campaign.md` |
| `docs/divergences/accepted/rom1/characters.md` |
| `docs/divergences/accepted/rom1/client-mission-screen.md` |
| `docs/divergences/accepted/rom1/client.md` |
| `docs/divergences/accepted/rom1/combat.md` |
| `docs/divergences/accepted/rom1/dialogue.md` |
| `docs/divergences/accepted/rom1/inventory.md` |
| `docs/divergences/accepted/rom1/magic.md` |
| `docs/divergences/accepted/rom1/menus.md` |
| `docs/divergences/accepted/rom1/presentation.md` |
| `docs/divergences/accepted/rom1/saves-actions.md` |
| `docs/divergences/accepted/rom1/saves-city.md` |
| `docs/divergences/accepted/rom1/saves-entities.md` |
| `docs/divergences/accepted/rom1/saves-original.md` |
| `docs/divergences/accepted/rom1/saves.md` |
| `docs/divergences/accepted/rom1/simulation.md` |
| `docs/divergences/accepted/rom1/town.md` |
| `docs/divergences/accepted/rom2/audio.md` |
| `docs/divergences/accepted/rom2/campaign.md` |
| `docs/divergences/accepted/rom2/client.md` |
| `docs/divergences/accepted/rom2/combat.md` |
| `docs/divergences/accepted/rom2/general.md` |
| `docs/divergences/accepted/rom2/magic.md` |
| `docs/divergences/accepted/rom2/map-editor.md` |
| `docs/divergences/accepted/rom2/menus.md` |
| `docs/divergences/accepted/rom2/multiplayer.md` |
| `docs/divergences/accepted/rom2/orders.md` |
| `docs/divergences/accepted/rom2/saves.md` |
| `docs/divergences/accepted/rom2/town.md` |
| `docs/divergences/closed.md` |
| `docs/divergences/owner-accepted/base/campaign-and-town.md` |
| `docs/divergences/owner-accepted/base/client.md` |
| `docs/divergences/owner-accepted/base/dialogue.md` |
| `docs/divergences/owner-accepted/base/inventory.md` |
| `docs/divergences/owner-accepted/base/magic.md` |
| `docs/divergences/owner-accepted/base/map-editor.md` |
| `docs/divergences/owner-accepted/base/menus.md` |
| `docs/divergences/owner-accepted/base/mods-items-and-maps.md` |
| `docs/divergences/owner-accepted/base/mods-missions.md` |
| `docs/divergences/owner-accepted/base/mods.md` |
| `docs/divergences/owner-accepted/base/saves.md` |
| `docs/divergences/owner-accepted/base/simulation.md` |
| `docs/divergences/owner-accepted/rom1/audio.md` |
| `docs/divergences/owner-accepted/rom1/campaign.md` |
| `docs/divergences/owner-accepted/rom1/characters.md` |
| `docs/divergences/owner-accepted/rom1/client.md` |
| `docs/divergences/owner-accepted/rom1/combat.md` |
| `docs/divergences/owner-accepted/rom1/dialogue.md` |
| `docs/divergences/owner-accepted/rom1/inventory.md` |
| `docs/divergences/owner-accepted/rom1/magic.md` |
| `docs/divergences/owner-accepted/rom1/menus.md` |
| `docs/divergences/owner-accepted/rom1/mods.md` |
| `docs/divergences/owner-accepted/rom1/presentation.md` |
| `docs/divergences/owner-accepted/rom1/saves.md` |
| `docs/divergences/owner-accepted/rom1/simulation.md` |
| `docs/divergences/owner-accepted/rom1/town.md` |
| `docs/divergences/owner-accepted/rom2/audio.md` |
| `docs/divergences/owner-accepted/rom2/characters.md` |
| `docs/divergences/owner-accepted/rom2/client.md` |
| `docs/divergences/owner-accepted/rom2/magic.md` |
| `docs/divergences/owner-accepted/rom2/menus.md` |
| `docs/divergences/owner-accepted/rom2/mods.md` |
| `docs/divergences/owner-accepted/rom2/multiplayer.md` |
| `docs/divergences/owner-accepted/rom2/orders.md` |
| `docs/divergences/owner-accepted/rom2/saves.md` |
| `docs/divergences/owner-accepted/rom2/town.md` |
| `docs/divergences/unknown/base/audio.md` |
| `docs/divergences/unknown/base/campaign-and-town.md` |
| `docs/divergences/unknown/base/client.md` |
| `docs/divergences/unknown/base/combat.md` |
| `docs/divergences/unknown/base/inventory.md` |
| `docs/divergences/unknown/base/magic.md` |
| `docs/divergences/unknown/base/map-editor.md` |
| `docs/divergences/unknown/base/menus.md` |
| `docs/divergences/unknown/base/mods.md` |
| `docs/divergences/unknown/base/saves.md` |
| `docs/divergences/unknown/base/simulation.md` |
| `docs/divergences/unknown/rom1/audio.md` |
| `docs/divergences/unknown/rom1/campaign-world-map.md` |
| `docs/divergences/unknown/rom1/campaign.md` |
| `docs/divergences/unknown/rom1/characters.md` |
| `docs/divergences/unknown/rom1/client.md` |
| `docs/divergences/unknown/rom1/combat-orders.md` |
| `docs/divergences/unknown/rom1/combat.md` |
| `docs/divergences/unknown/rom1/dialogue.md` |
| `docs/divergences/unknown/rom1/inventory.md` |
| `docs/divergences/unknown/rom1/magic-casting.md` |
| `docs/divergences/unknown/rom1/magic-geometry.md` |
| `docs/divergences/unknown/rom1/magic.md` |
| `docs/divergences/unknown/rom1/menus.md` |
| `docs/divergences/unknown/rom1/presentation.md` |
| `docs/divergences/unknown/rom1/saves-actions.md` |
| `docs/divergences/unknown/rom1/saves-city.md` |
| `docs/divergences/unknown/rom1/saves-entities.md` |
| `docs/divergences/unknown/rom1/saves-original.md` |
| `docs/divergences/unknown/rom1/saves.md` |
| `docs/divergences/unknown/rom1/simulation-orders.md` |
| `docs/divergences/unknown/rom1/simulation-pursuit.md` |
| `docs/divergences/unknown/rom1/simulation.md` |
| `docs/divergences/unknown/rom1/town-shop-and-tavern.md` |
| `docs/divergences/unknown/rom1/town.md` |
| `docs/divergences/unknown/rom2/audio.md` |
| `docs/divergences/unknown/rom2/campaign-map-content.md` |
| `docs/divergences/unknown/rom2/campaign.md` |
| `docs/divergences/unknown/rom2/characters.md` |
| `docs/divergences/unknown/rom2/client.md` |
| `docs/divergences/unknown/rom2/combat.md` |
| `docs/divergences/unknown/rom2/general.md` |
| `docs/divergences/unknown/rom2/magic-spells.md` |
| `docs/divergences/unknown/rom2/magic.md` |
| `docs/divergences/unknown/rom2/map-editor.md` |
| `docs/divergences/unknown/rom2/menus.md` |
| `docs/divergences/unknown/rom2/multiplayer.md` |
| `docs/divergences/unknown/rom2/orders-by-kind.md` |
| `docs/divergences/unknown/rom2/orders.md` |
| `docs/divergences/unknown/rom2/saves-records.md` |
| `docs/divergences/unknown/rom2/saves-town.md` |
| `docs/divergences/unknown/rom2/saves.md` |
| `docs/divergences/unknown/rom2/town-shop.md` |
| `docs/divergences/unknown/rom2/town.md` |
