# Every save point writes a save

## Result

A mission save no longer stops with an error when the game cannot match a group, a spell
effect or a fallen body to the saved record; it writes the save from what it has. A town
record built for the party no longer stops over a timed potion, an item that came back from a
mission or a pack whose weight record is stale. What the save cannot hold is named as engine
debt in the divergence ledger instead of refusing the save. Both games.

## Authority

- Owner ruling: SAV is the only save format; every save point writes SAV; a field is written
  from the current state, then an evidence rule, then the loaded document, then a constructor
  value; a field with none of these is engine debt, never a refused save.
- DIV-6676 Group graph gap; DIV-6677 effect gap; DIV-6678 sale history replay; DIV-6679
  city Human basis; DIV-6680 city items; DIV-6681 dead actor binding.

## Rules

1. When a Group cannot be bound, the mission save writes; every actor loads back, the Group's members in no Group.
2. When a member carries a timed potion or a pack without a load snapshot, the town record writes.
3. When a worn item carries a runtime identity, the town record writes it under a minted identity.
4. When a member's load snapshot disagrees with its rebuilt basis, the city Human is written from current values.
5. When a load snapshot is stale or absent, the pack is written with the total of its written contents.
6. A retained dead actor the loaded document never held is written by the mission save and loads back.
7. A released spell delivery leaves only the accepted native-policy effect notices.

## Code

Every former refusal and what it writes now:

| kind | its one builder | change |
|---|---|---|
| mission SAV document | `pkg/game/worldsave.go` currentWorldDocument | Group gap: document Groups (DIV-6676); effect notice: effect left out or document record (DIV-6677); dead key two objects or none: highest object or body left out; terminal actor with no object: not written; health past the SAV width: clamped; retired record with no tuple: kept (DIV-6681) |
| mission SAV constructor | `pkg/game/currentworldbuild.go` materializeCurrentWorld | Group roster gap: the Group is left out, its members get constructed roots (DIV-6676) |
| Group projection | `pkg/game/savgroupnew.go` projectSavedGroupRoster | Group field and actor root errors (`currentgrouproots.go`) become gaps; retirement keeps the document Groups on a gap; current actions and archive skip a left-out Group (DIV-6676) |
| city Human record | `pkg/game/nativecityhuman.go` nativeCityHumanState | retained basis, timed potion, load snapshot, derive: current Human (DIV-6679) |
| city item records | `pkg/game/nativecityitems.go` nativeCityAttachItems | object identity, retained basis, no or stale snapshot: current items (DIV-6680) |
| city document | `pkg/game/nativecity.go` nativeCityData | the approximate twin is removed; one mode |
| sale history replay | `pkg/game/originalcity_sales.go` replayCityMember | unchanged: not on a save route; a failed replay leaves the trade ordinary (DIV-6678) |

## Proof

| test | rules |
|---|---|
| `TestSaveWritesPastProjectionGaps` | 1, 6 |
| `TestTownSaveWritesRetainedMemberState` | 2, 3 |
| `TestNativeMission1173MaintainedPoolsAndTypedLoad` | 4 |
| `TestNativeMission1173CountedPackAndCurrentBook` | 5 |
| `TestNativeCityItemsRefuseMissingAndRetainedOperands` | 5 |
| `TestReleaseSpellDelivery1183InstalledRulesAndNativeSave` | 7 |

Release tests at the release: `TestReleaseGeneratedRuntimeIDsFitCommandMembers` and the
release tests in `spelldelivery1183_release_test.go`.

## Open debt

- Timed potion, retained item registry and retained Human basis have no city field (DIV-6679, DIV-6680).
- Group shapes, effect shapes and unbound dead bodies have no producer (DIV-6676, DIV-6677,
  DIV-6681); a left-out Group's own fields are lost, and the effect gap path has no new test.
- The town return still refuses some members: `nativeMissionHuman` and `nativeMissionItems`
  (timed potion, retained basis, invalid load, pools or combat basis that differ), and
  `applyCurrentCityHuman` (invalid load, Hero against the load). The save writes; the town loses
  its retained record or the player sees the invariant error.
- The second game's town test has no hire: the companion fixture is first-game data.
- The player's town SAVE never used the city record builder; rules 2, 3 and 5 reach players only
  through the mission-to-town record.
- Owner-accepted, no debt: DIV-6677.
