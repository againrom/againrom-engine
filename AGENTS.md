# AGENTS.md — engine

This repository is the public game engine, licensed GPL-3.0-or-later;
`knowledge/` is its pinned evidence snapshot. This file is the whole rule set.
When a task or issue names reserved IDs, extra checks or where to report,
follow it.

## Boundaries

- `knowledge/` is the pinned public snapshot of research and the authority on
  ROM1 behaviour this repository can cite. Read one claim with
  `cd knowledge && go run ./tools/claim <ID>` and cite the claim, not a
  remembered paraphrase. Againrom code and tests are never evidence about ROM1.
  `knowledge/` is read-only here; only its pin moves.
- The maintainers decide what Againrom does. A difference from ROM1 is one row in
  `docs/divergences/<state>/<game>/<file>.md`: the state comes from the row's
  Type, Status and Owner directive cells, the game is `rom1`, `rom2` or `base`
  (both games or a surface of our own), the file is its subject, and a row whose
  state changes moves. `docs/divergences/README.md` is the index and row format
  and takes no rows. `internal/divledger` is the one reader of the ledger.
- Never commit an install byte, extracted game asset, player save, screenshot,
  generated render, original program code, or source whose licence does not
  admit it into a GPL-3.0-or-later work. A licensed open-source component
  enters only as `docs/engine/PROVENANCE.md` admits it, with its notice and licence
  text. Lawful installs are read-only inputs. A tool that can write takes an
  explicit output path and never defaults into an install. The game's
  automatic player profile is the one exception: when the executable is
  inside an install, use `Againrom/` beside it, or the user configuration
  directory's `Againrom/` when that profile cannot be written. Only that
  selected profile may be written; installed files and explicitly selected
  install destinations remain fenced.
- One checkout has one committer. Preserve unrelated and pre-existing changes;
  never clean, reset or rewrite another checkout's work.

## Attribution

Nothing identifies the tool, model, vendor or session that produced a change:
not a commit message, tag, branch name, pull request, review report, code
comment or repository file. That excludes `Co-Authored-By` trailers naming an
assistant, session links such as `Claude-Session:`, "Generated with" lines,
model names and model IDs, and task trailers. Commits that land on `main`
carry the project identity `Againrom <noreply@againrom.invalid>`. Story,
experiment, claim and divergence IDs are project identifiers and remain
allowed. Naming the model or effort an agent runs on in agent or tool
configuration is configuration, not attribution. The repository's agent
settings turn off automatic commit and pull-request attribution.

## Shape of the code

- `pkg/sim` owns deterministic game state and rules. `pkg/mapload` and other
  decoders turn installed data into typed values. `pkg/game` owns session,
  input, UI orchestration and persistence wiring. `pkg/render` draws; `cmd/*`
  are thin runnable tools and witnesses. Dependencies point inward: a renderer
  is never the authority for simulation state, and a loader never enacts
  gameplay policy.
- `pkg/game.FrontEnd` is the composition root and declares no field of its own.
  Every field belongs to one of five embedded components: `InstallResources`,
  `RuntimeServices`, `CampaignSession`, `Presentation`, `PersistenceContext`.
  `CampaignSession` is exactly what `resetSessionForNewGame` drops, and a test
  enforces that equality. `internal/archtest` ratchets the total field count and
  the number of non-test functions reaching three or more components through a
  FrontEnd value. Both may only fall; a fall rewrites
  `internal/archtest/composition_baseline.go` in the same commit
  (`go run ./internal/archtest/cmd/composition`).
- `sim.Command` stays a compact tagged union, but nothing outside
  `pkg/sim/command.go` writes one as a composite literal. Use the typed
  constructor for its kind (`MoveTo`, `Attack`, `CastAt`, `Equip`,
  `SetPlayerParameter` and the rest): pure field assignment, no validation,
  clamping or defaulting. A new command kind needs a constructor.
  `internal/archtest` holds production literals at zero and ratchets the test
  count in `internal/archtest/commandliteral_baseline.go`
  (`go run ./internal/archtest/cmd/commandliteral`).
- One builder per kind. A kind is anything the engine builds more
  than once: a screen, room, dialog, widget, save or load path, document
  producer, loader or decoder, record writer, a game or locale branch, or a
  test that several call sites ask (sight, busy). Before adding code that
  builds, reads, writes or decides an instance of a kind the engine already
  has, find its builder and extend it with data. A sibling function, a copied
  loader, a parallel type or a new branch on game identity is a second
  builder. A second builder needs a maintainer-approved decision that the task
  or pull request states; without one it is a review finding. If a fix needs a builder that
  does not exist, make the builder first: the existing instances built
  unchanged, the new one added as data. A kind made one builder gets a guard
  in `internal/archtest` only where a cheap static source check states it; no
  installed or release test serves this.

## Naming and comments

- No identifier, file name or comment carries a story or experiment number.
  `internal/storyguard` enforces this for Go identifiers, `.go` file base names
  and comment text, and ratchets directory names
  (`docs/story/<range>/<NNNN>` exempt), non-`.go` file names, struct tags,
  story-shaped string literals and comment groups over 12 lines. Non-test
  identifier and `.go` file counts are zero; every other count is a
  falling-only baseline.
- A genuinely numeric identifier that only coincides with the range (a code
  page, a physical constant, a frozen gob field name) goes in `notAStoryNumber`
  in `internal/storyguard/scan.go` with its reason; `TestNotAStoryNumber` pins
  that list, so the same commit states what was added.
- A comment says what the code does and why. It is not a log of how or when that
  was decided, who reviewed it, or which story wrote it. A bare `DIV-` or claim
  ID may stand alone; a retired spec clause, calendar date, raw ROM1 address,
  `FUN_` name or `EXP-` citation never belongs in code. `internal/storyguard`
  ratchets each form and total comment bytes: a rise fails the build, a fall
  updates `internal/storyguard/baseline.go` in the same commit. Keep a comment
  group to 12 lines or fewer; the count of longer groups may only fall.
- A comment-only change proves itself with
  `scripts/check-comment-only-change.sh <base-ref>`, which entitles it to skip
  the release, scenario and milestone chains. A sweep that drives a counter to
  zero names `internal/storyguard/baseline.go` with `--allow-moved`.

## Compatibility surfaces

- Simulation and saves are compatibility surfaces. Never use wall time, global
  randomness, map iteration order, pointer identity or presentation-only state
  to decide hashed behaviour. A new persisted field needs a deterministic default
  for every old save this project has written. Reject corrupt input with a
  bounded error; never allocate from an unchecked installed count.
- Game SAVE/LOAD uses SAV. `encoding/gob` remains only in test instruments,
  including DTO comparison copies in `pkg/formats/sav/document_data_test.go`
  and cross-process witness sidecars in
  `pkg/game/timedautosave_release_test.go`. These are not supported game-save
  inputs. A sidecar producer and its test reader must change together.

## Making a change

1. Reproduce the smallest failing behaviour and name its production route.
2. Add a focused regression test or an independently constructed witness.
   A test never pins the digest of a whole save: it names the fields.
3. Implement the complete player-facing slice, including persistence and UI
   only where that result reaches them.
4. While editing: `git diff --check`, `gofmt`, focused tests; `go build ./...`
   when command or public compile surfaces change; `go vet ./...` for
   concurrency, unsafe or broad refactors. On the final commit, once: its
   focused tests, `scripts/check-fast.sh` (gofmt, the asset scan, and every
   package compiled with its fast set: the ordinary tests faster than the
   limit, fastest first within the package's time budget, and every test the
   last full run did not time; bounded at 60 seconds), beside it
   `go test -trimpath ./internal/archtest`, which that gate leaves out, and any checks the task
   names. Also once, beside it: `scripts/check-touched.sh <base>` with
   `AGAINROM_ASSETS` set to a lawful install (any language). It runs the
   ordinary and release tests the change can reach, within 180 seconds, and
   reports its counts (selected, run, passed, failed, left). Whole packages,
   the whole `go test ./...`, the release set and the scenarios run at a
   release, the guard packages in review; none runs for a change unless it is
   the focused test of the change.
   A tool you run to inspect behaviour from a linked Git worktree is built with
   `scripts/build-tools.sh <output-dir> [package...]`; a plain `go build`
   there stamps the enclosing repository's revision, not the worktree's.
5. For shipped-data, save or visual behaviour, name the release
   witnesses that must run. Fixture-only tests never claim install validation.
6. Commit on a branch and open a pull request that states the base, changed
   files, each kind the change touches with the builder it used, evidence and
   remaining Unknowns. Maintainers review and land it.

A story writes one `docs/story/<range>/<NNNN>/story.md` (story 1643 lies in
`1601_1700`) in the form `docs/engine/STORY-FORMAT.md` states: a plain Result,
numbered Rules each named by a Proof row, at most 6144 bytes. Long evidence goes
to the review report. `internal/storydoc` checks it.

Read `docs/engine/HARNESS-CASEBOOK.md` only when a rule appears inapplicable, a review
repeats the same failure shape, or a new rule is proposed.

## Prose

Write documents in English.

- Lead with the result. State facts directly.
- Use short sentences, concrete nouns, exact counts, paths, commits, and
  confidence levels.
- Separate observation, inference, maintainer direction, and Unknown. Do not turn a
  bounded search into a universal claim.
- Name the input and instrument beside a derived number. A conclusion may claim
  no more than the evidence excludes.
- Prefer one technical term throughout. Do not use synonyms to make repeated
  facts sound new.
- Do not narrate the order in which facts were discovered. Git and journals
  carry chronology.
- Do not repeat a conclusion for emphasis, dramatize certainty, address a
  document's reader personally, or add motivational prose.
- Use headings that name content. Use a table only for exact repeated fields and
  a list only when order or enumeration matters.
- A negative result says what was searched, over which population, and what was
  not found.
- A review finding names the player or hashed-state effect first, then the
  mechanism and evidence.
- Historical records remain frozen. Editing a living document does not require
  rewriting quoted or archived prose.

Before keeping a paragraph, ask: does it change a decision or preserve
evidence; is the same fact already in a canonical file; can a script print it
instead? If all three answers are no, delete it.
