# docs

| Folder | Content |
|---|---|
| `story/<range>/<NNNN>/` | one folder per story, a hundred to a range: `1_100` (0000 included), `101_200`, ..., `1001_1100` |
| `divergences/` | the divergence ledger: `README.md` is its index and row format, `<state>/<game>/` holds the rows, live ones only |
| `mods/` | what a modder reads: the lessons `FIRST-MAP.md` and `FIRST-MOD.md`, the reference `MODS.md`, `MAPEDIT-MCP.md`; in Russian the lessons as `.ru.md` and `MODS.ru.md`, a guide to the reference |
| `engine/` | what a contributor reads: architecture, domains, provenance, quality-of-life additions, the SAV supplement, the story format, the harness casebook, the Windows release |
| `archive/` | closed records: `HOTFIXES.md`, `hotfix/`, `proposals/`, the test audit; `changelog/`, the releases older than the newest three |

## Old paths

Stories and `archive/` are frozen and still name the
paths of their time. Read an old path as follows.

| Old path | New path |
|---|---|
| `docs/<NNNN>...` | `docs/story/<range>/<NNNN>...` |
| `docs/DIVERGENCES.md` | `docs/divergences/README.md`; for one row, search `docs/divergences/` for its ID |
| `docs/divergences/<area>.md` | the row's file under `docs/divergences/<state>/<game>/`; search for its ID |
| `docs/DIVERGENCES-CLOSED.md`, `docs/divergences/closed.md` | removed: a closed row has no file; read it at tag `v0.179.0` |
| `docs/MODS.md`, `docs/MAPEDIT-MCP.md` | `docs/mods/` |
| `docs/HOTFIXES.md`, `docs/hotfix/`, `docs/proposals/`, `docs/TEST-AUDIT-*.md` | `docs/archive/` |
| any other `docs/<NAME>.md` | `docs/engine/` |
