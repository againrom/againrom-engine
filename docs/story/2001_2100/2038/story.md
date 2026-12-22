# Mission triggers and ground loot across saves

## Result

In the first game, an action or check can refer to a unit, group, player or building missing from the mission.
The mission skips that entry when building its script. A trigger referring to it uses the first action or check.
Loading an original save uses the records present in that save. Loot on one tile shares one sack number,
assigned when the map first lists that tile and kept across saves.

## Authority

- DIV-2792, TRIG-BIND-010 and TRIG-BINDORDER-101 establish which entries take slots and which slot a trigger reads.
- SAV-1705 identifies the two binder calls. SAV-1337 places the second after roster restoration on LOAD.
- DIV-1248 requires established consumers only. SESSION-149 leaves the single-player roster size Unknown.
- SESS-072 through SESS-074 distinguish the control word, the matrix column and the announcement flag.
- SESS-MAP-010 and AI-DIPLO-004 put the transfer before new session construction. AI-1307 reads a view message.
- DIV-3098, TERR-228, SAV-SACKENTRY-590 and MOVE-338 separate ground cell registration from sack numbering.
- ITEM-SPAWN-026 and ITEM-295 support using first occurrence in the map list as creation order.
- SAV-1368 gives each new sack the lowest free runtime id. DIV-4106 applies this rule to both games.

## Rules

1. A missing map unit, group, player or building costs no action slot or ordinary check register in a ROM1 mission.
2. A trigger naming such an entry uses slot zero. A check above opcode 0x10002 shares the next register.
3. Original saves bind before register presets. Saved programs keep their slots and messages follow those slots.
4. Player control retains all 32 bits through saving and loading.
5. Each distinct ground tile gets one sack id in first appearance order. Saving and loading preserve those ids.

## Code

| kind | its one builder | change |
|---|---|---|
| Script rules | `scriptprofile.For` | Select record checks for native ROM1 scripts. |
| Mission program | `Mission.bindScript` | Share the start compiler, report and companion objective with original LOAD. |
| Script references and slots | `ScriptCompiler.Compile` | Supply record sets to `bindParams` and number surviving nodes in `compileScriptFrom`. |
| Trigger announcements | `mapload.ScriptRaises` | Read compiled slots at creation and in `restoreCurrentScriptProgram`. |
| Original SAV load | `originalLoadSteps` | Bind admitted actors, groups, players and buildings before session import. |
| Map objects | `fromALMRoster` | Keep authored ground coordinates in `Start` before the world sorts cells. |
| Runtime ids | `World.InsertSackRuntimeIDs` | Pass creation order from `startMission` to the shared `RuntimeIDSet.LowestClear` allocator. |
| SAV output | `generatedDocumentBuilder.currentSpatial` | Check the stored sack token and cell key without changing the layout. |

## Proof

| test | rules |
|---|---|
| `TestMissionScriptBindsOnlyPresentRecords` | 1, 2, 3 |
| `TestASlotNamingAnUnbuiltNodeRaisesSubscriptZerosMessage` | 2 |
| `TestCurrentScriptProgramSAVCyclesAndNextPass` | 3 |
| `TestAuthoredPlayerControlSurvivesMissionAndColdRestore` | 4 |
| `TestCurrentParticipantCaptureOverridesStaleDocumentAndColdSave` | 4 |
| `TestMissionSackIDsFollowFirstGroundRecord` | 5 |

Release tests at the release include `TestReleaseScriptUnbuiltNodeCensus`,
`TestReleaseOriginalSessionRegistersRestoreOnLoad1130`, `TestReleaseMissionStartPlanesAgainstTheRestartSlots`,
`TestReleaseSackWithoutCellKeyKeepsItsToken` and `TestReleaseGeneratedRuntimeIDsFitCommandMembers`.

## Open debt

- DIV-2792 needs an original save after scripted withdrawal to tell whether the withdrawn record still resolves.
- DIV-1248 needs the single-player join roster and actual announcements. The matrix witness stays in DIV-5383.
- DIV-3098 needs a first original save to compare sack tokens and cell identities. Writer order stays in DIV-3097.
