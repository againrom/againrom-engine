# A creature a spell summons keeps its tie to its caster while it lies felled

## Result

In the second game a creature that a Summon spell raised no longer loses its tie to its caster the moment a blow
fells it. It lies fallen through its fall countdown with its health as the blow left it, still counted by the
summon cap. When the countdown ends it dies as the cap's own kill does if the blow took it to -10 or below; if
the blow left it at -9 to 0 it stays fallen and tied. The cap's own kill is unchanged.

## Authority

- R2-ENGINE-3038: a keyed summon taken to -10 or below gets the death stores (health -10000, key 0) at its
  countdown's end; at -9..0 it stays fallen with its key. R2-ENGINE-776: the death stores themselves and the cap.
- R2-ENGINE-3271: an observed run of the cap kill (-10000, key 0, then -10001 and kind 5 by corpse ageing).
- DIV-4388 names keeping the key through a felled summon's countdown as the story candidate.
- Epic 134 questions 33 and 34. Question 34 (the cap's pick stores -10000 and clears the key at once) was already
  built; only the look of its final corpse kind stays Unknown.

## Rules

1. When a blow takes a summoned creature to zero health or below, its health and key stay as the blow left them.
2. When its countdown ends and its health is -10 or below, its health becomes -10000 and its key is cleared.
3. When its countdown ends and its health is -9 to 0, it stays fallen and keeps its key.
4. When the summon cap picks a creature, it gets -10000 and loses its key in that same pass.
5. A first-game World, and any actor with no key, behaves as before.

## Code

| kind | its one builder | change |
|---|---|---|
| death transition | `pkg/sim/step.go` clearFelled | no longer stores the summoned death on any fall |
| summon cap | `pkg/sim/secondspell.go` summonCapPass | stores the summoned death itself |
| fall countdown and teardown | `pkg/sim/decaypass.go` decayDwellBody | stores the summoned death at the countdown's end |

## Proof

| test | rules |
|---|---|
| `TestSecondKeyedDeathStoresTheSummonedHealthAndTheBodyLeavesAfterItsDwell` | 1, 2 |
| `TestSecondKeyedFallAboveTheDeathThresholdKeepsItsKey` | 1, 3 |
| the cap-pass tests of `summoncap_test.go` | 4, 5 |

Release tests at the release: none.

## Open debt

- The loss of one health every fourth pass for a body at -9 to -1, and a kind above 1 dying at any health
  (R2-ENGINE-3038 amendments, Medium): not built. The look of the cap kill's kind 5 and its -10001 stay Unknown.
