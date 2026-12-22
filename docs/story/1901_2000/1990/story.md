# The list page reads what a role adds as one data row

## Result

Nothing a player sees changes. The list page (Load, character list, map choice, Save) is built by one builder over
role rows. What a role adds beside the list (a poll, a side control, an Ok gate, a cursor gate) is one
side data value on the row, not separate hook fields tested one by one in the step code.

## Authority

- Owner: «Делай не спрашивай»; architecture audit `arch-audit-977ce051` row 5 (list page builder, K-302).

## Rules

1. A role with no side is the plain list page: no poll, no side control, the page's own Ok rule, a moving cursor.
2. The page reads the side through its methods and never asks which role is open.
3. The multiplayer map choice is the one role that sets a side; its behaviour, screens and goldens are unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| list page role | `listRole` row, `pkg/ui/listrole.go` | the five hook fields become one `side *listSide` |
| side reads | `listSide` methods, nil safe | `stepPage`, `paintPage`, the Ok gate call them without role tests |

## Proof

| test | rules |
|---|---|
| existing `./pkg/ui` tests, goldens unchanged | 1, 2, 3 |

## Open debt

- The page flags `plaques`, `preview` and `blocked` in `pkg/ui/savepage.go` stay on the page data, not on the role.
