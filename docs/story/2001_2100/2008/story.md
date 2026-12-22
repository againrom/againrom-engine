# The save rows state the engine without the retired AGS format

## Result

No player-visible behaviour changes. The fourteen divergence rows that still named AGS as a
fallback or a carrier now state what the engine does and what remains as engine debt or an
Unknown. The owner ruling keeps SAV as the only save format and retires AGS. Historical AGS
world intake is removed from these rows.

## Authority

- Owner: «Запускай 8 историй по расхождениям друг за другом».
- Owner ruling: SAV is the only save format; AGS is retired and is never a fallback.
- Owner ruling: use current state, then an evidence rule, then loaded bytes, then a constructor
  value; otherwise name engine debt, never a refused save.
- Rows DIV-792, DIV-786, DIV-1132, DIV-698, DIV-1169, DIV-1215, DIV-1187, DIV-1344,
  DIV-1198, DIV-1199, DIV-1200, DIV-1203, DIV-338 and DIV-675.

## Rules

1. The fourteen rows keep their ids, nine cells and claim citations; no row cites an experiment.
2. Each remaining part names engine debt or an original-run Unknown; no row names AGS as a fallback.
3. The area files keep their row counts, size ceiling and index entries; this story fits the format.

## Code

| kind | its one builder | change |
|---|---|---|
| divergence row | `docs/divergences/*.md` by subsystem | 14 rows rewritten; none closed |
| story document | `docs/2008/story.md` | the wording pass is recorded |

## Proof

| test | rules |
|---|---|
| `TestLedgerRowsUnique` | 1 |
| `TestLedgerCitationsResolve` | 1, 2 |
| `TestLedgerRowsCiteNoExperiment` | 1 |
| `TestLedgerAreaFileSizeCeiling` | 3 |
| `TestIndexListsEveryAreaFile` | 3 |
| `TestStoryDocumentsFollowTheFormat` | 3 |

Release tests at the release: none.

## Open debt

- The fourteen rows stay open for the original runs and claims their revisit conditions name.
