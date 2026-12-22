# Second-game session modes drive the blessed attacker's server rule

## Result

A second-game multiplayer session now reads its game type from the session settings file. In a deathmatch or teamplay
session, a blessed human attacker strikes with a first damage pair four times larger, and a blessed caster's damage
spell rolls base and spread four times larger in 8 bits. Bless and Curse cast in those sessions never win their own
chance draw. Cooperative and arena sessions, single player and the first game play as before.

## Authority

- Claims: R2-ENGINE-4263, R2-ENGINE-4264, R2-ENGINE-4270, R2-SESSION-506, R2-SESSION-507.
- Owner direction for story 1963: close second-game fidelity question 32.
- Rows: DIV-6410 and DIV-5295 narrowed.

## Rules

1. A session reads the GameType key of its settings file; a missing file, key or unknown value is cooperative.
2. In deathmatch or teamplay, a Human attacker holding Bless strikes with base and spread x4 before the Bless draw.
3. In deathmatch or teamplay, a caster holding Bless rolls a damage spell with base and spread x4 in 8 bits.
4. In deathmatch or teamplay, Bless and Curse take chance 0 and duration power x 16.
5. Cooperative, arena, single player and the first game keep their blows, spells and entry hashes.

## Code

| kind | its one builder | change |
|---|---|---|
| session settings | `pkg/game/mapsession.go` sessionGameType | GameType read from the settings file |
| session entry | `pkg/game/missionentry.go` startMission | game type placed in the table's build rules |
| build rules | `pkg/sim/buildrules.go` BuildRules | GameType field, never encoded |
| blow resolver | `pkg/sim/combat.go` effectsFirstBlowValue | x4 pair by session rule |
| spell apply | `pkg/sim/spell.go` applySpellDamage, pointEffect | x4 bytes and chance 0 by session rule |

## Proof

| test | rules |
|---|---|
| `TestMultiplayerSessionGameType` | 1, 5 |
| `TestSessionBlessBlowAndSpell` | 2, 3, 4, 5 |

Release tests at the release: none.

## Open debt

- DIV-6410: creature +0x30 test, selector 6 factor, EN server; DIV-5295: penalty arms of modes 1 to 3.
