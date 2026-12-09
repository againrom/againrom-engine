# A mission start changes a character's statistics, skills and gear

## Result

A mod's mission can now change any character the catalog names, or the main hero, when the mission starts
fresh: set or raise and lower his four statistics and five skills, put items in his pack and dress him. He
keeps the change after the win, also a character kept in an original save's state and a party that waits in
its save while a guest plays. A companion the map places, met or not, enters changed, as in mission 70. A
saved game loaded inside the mission changes no one again. The editor's Missions page and its tools write it.

## Authority

- Owner: «править можно любого чтобы не плодить проверок», «правка навсегда»,
  «только при старте миссии», «хоть для тех кто сидит в состоянии sav в загашнике».
- HERO-JOIN-120, HERO-JOIN-122: a map's companion placement is an npc record the campaign fills with one
  person; MISSION-ARM-006: the npc arm is tested before the definition id.
- ITEM-212: a member constructed on entry wears his Weapon's Spell as the template equip builds it.

## Rules

1. A row's adjust names each character once, by catalog key or the hero; an unknown key or item is refused.
2. A companion placed on the mission's map, met or not, enters changed and joins with the change.
3. A saved game loaded inside the mission changes no one again.
4. A waiting record off the map takes the change once, when the mission is won (the engine's choice).
5. Values stay within 1..100, or the skill cap where lower; a worn piece a new one replaces goes to the pack.
6. A character kept in an original save's state, a party's stashed save included, takes statistics, skills and gear.
7. The Missions page's adjust rows and write_mission write the field; mod_missions reads it back.
8. A constructed companion whose skill or gear changes keeps his staff's spell.
9. An item a person on the map has no room for lies on the ground at his cell; no start or win is refused for it.

## Code

| kind | its one builder | change |
|---|---|---|
| mission row reader and writer | `pkg/mod/missions.go:610`, `missionwrite.go:133` | `adjust.go:47`; value text `:135`, `:147` |
| person a key names; waiting records | `characteradjust.go:44` adjustFor; `modmission.go:159` withWaiting | stash records at the win, `characteradjust.go:235` |
| map placement, met or unmet | `pkg/mapload/handover.go:131` metPlacements, `:90` RegistryNPC | Table.Adjust mints changed |
| statistics and skills | `guestrows.go:79` setMemberSkill; save state `sourceequipment.go:47` | `:28` Earn, `humanstate.go:187` |
| gear on a character | `pkg/mapload/partygear.go:20` WearPartyCells | save state: `characteradjust.go:164`; no room: `:81`, ground: sacks of `sim.NewStructuredWorld`, `start.go:908` (`fromalm.go:577`), `handover.go:166` |
| worn form of a new carry | `pkg/mapload/start.go:951` MintedEquipment | `townshell.go:543`, `partygear.go:20` |
| Missions page row tables | `mapeditormodcontrols.go:390` rowTableKey | `:400` editAdjust, `mapeditormodfields.go:399`; one character parser `:354`, `:374` |
| mod_missions rows | `mapeditormodplace.go:35`, `pkg/ui/mapeditorcommandwindow.go:613` | `adjust` rows |

The save state's holder is the member's carried source Human (`sourceequipment.go:72` HasSourceActor): its
derive (`:47`), the town's wear (`:80`, slot `shoproom.go:683`) and the pack write (`partyitemhome.go:377`).
A party waiting in its save (`modmission.go:37`) is read by `originalsave.go:841` and rejoins under the
changed records (`joincatalog.go:180`). A map unit that is no catalog character has no key, so no row names it.

## Proof

| test | rules |
|---|---|
| `TestAdjustChangesThePlacedCompanionOnceAndHeKeepsIt` | 2, 3, 5, 9 |
| `TestAdjustChangesAWaitingRecordOffTheMapOnce` | 3, 4, 5, 6 |
| `TestParseMissionsRefusalsNameFileAndLine`, `TestMissionWriterPartyOptionalsAndReorder` | 1, 5 |
| `TestWriteMissionTwoFieldsIsOneUndoStep` | 7 |
| `TestMissionStartBuildsTheWornSpellOnlyForAConstructedMember` | 8 |

Release tests at the release: `TestReleaseModMissionGuestPlaysAndJoins` (EN and RU) as the witness owed.

## Open debt

- A waiting record off the map (the win's registry change) stands in no world: an item he has no room for is skipped,
  not placed.
- The ground arm is proved by a scratch probe (no room forced, a placement and the party), not by a committed test.
