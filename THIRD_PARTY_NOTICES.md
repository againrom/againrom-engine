# Third-party notices

AgainROM is licensed under GPL-3.0-or-later (see `LICENSE`). This file inventories
the third-party open-source modules compiled into AgainROM binaries, together with
their licenses; the full license texts live under `LICENSES/`.

## Compiled third-party modules

The Linux AppImage also embeds AppImage/type2-runtime `20251108` (MIT),
source `dd6cebedcbddde9c82f89b011e8e1d40b6e43868`, with musl (MIT), libfuse
(LGPL-2.1-or-later), squashfuse (BSD-2-Clause), zstd (BSD-3-Clause), zlib
(Zlib) and mimalloc (MIT). Its notices and licence texts are inside the
AppImage at `LICENSES/AppImage-runtime.txt` and `LICENSES/LGPL-2.1.txt`.
Source and build instructions: https://github.com/AppImage/type2-runtime/tree/20251108.
The tar.gz, Windows and macOS packages do not contain this runtime.

AgainROM depends on the Go standard library plus the modules below: CP866 string
decoding for the `pkg/formats` tier, CPU font rendering, and Ebitengine (with
its transitive dependencies) for the `pkg/ui` and `cmd` tiers.
Every `go test ./...` run cross-checks this list against `go.mod`'s `require` set
by way of `internal/notices`, which fails if the two disagree.

| Module | Version | License (SPDX) |
|---|---|---|
| `golang.org/x/text` | v0.41.0 | BSD-3-Clause |
| `github.com/hajimehoshi/ebiten/v2` | v2.10.5 | Apache-2.0 |
| `github.com/hajimehoshi/bitmapfont/v4` | v4.2.0 | Apache-2.0 |
| `golang.org/x/image` | v0.45.0 | BSD-3-Clause |
| `github.com/ebitengine/gomobile` | v0.0.0-20260820040257-d11f821a26a6 | BSD-3-Clause |
| `github.com/ebitengine/hideconsole` | v1.0.0 | Apache-2.0 |
| `github.com/ebitengine/oto/v3` | v3.5.0 | Apache-2.0 |
| `github.com/ebitengine/purego` | v0.11.0 | Apache-2.0 |
| `github.com/jfreymuth/pulse` | v0.1.3 | MIT |
| `github.com/pierrec/lz4/v4` | v4.1.29 | BSD-3-Clause |
| `golang.org/x/sync` | v0.22.0 | BSD-3-Clause |
| `golang.org/x/sys` | v0.47.0 | BSD-3-Clause |
| `go.starlark.net` | v0.0.0-20260930220527-d7438c5a85ac | BSD-3-Clause |

The x/image license is the retained `LICENSES/BSD-3-Clause.txt` (Copyright
2009 The Go Authors). The lz4 module's full text, including Copyright (c)
2015 Pierre Curto and its named endorsement clause, is retained separately
in `LICENSES/lz4-BSD-3-Clause.txt`. The Starlark interpreter's license (Copyright (c) 2017 The Bazel Authors) is retained in
`LICENSES/starlark-BSD-3-Clause.txt`. bitmapfont uses `LICENSES/Apache-2.0.txt`.
The PulseAudio client's MIT license (Copyright (c) 2019 Johann Freymuth) is
retained in `LICENSES/pulse-MIT.txt`; Linux builds use it for audio output.
Ebitengine's `NOTICE.md`, which reproduces the licenses of the code it bundles
(GLFW, Go, go-gl/gl, go-gl/glfw and oksvg), is retained verbatim in
`LICENSES/ebiten-NOTICE.md`.

## Source-derived (ported) code

Some packages are a from-scratch Go port of a third-party C library's
algorithm rather than a compiled Go module: there is no `go.mod` `require`
line to cross-check, so `internal/notices` covers this table separately (see
below) instead of through the module-vs-`go.mod` diff above.

| Path | Library | Version | Author | License (SPDX) |
|---|---|---|---|---|
| `pkg/video/smacker` | libsmacker | 1.2.0 | Greg Kennedy | LGPL-2.1-or-later |
| `pkg/intmath` (`portable.go`) | Go standard library, `math` | 1.26.1 | The Go Authors | BSD-3-Clause |

`pkg/video/smacker` decodes the Smacker (`.smk`) cutscene container and its
DPCM audio in pure Go, ported file-by-file from libsmacker 1.2.0's C source
(upstream: `libsmacker.sourceforge.net`) for auditability against the
original. The original library is LGPL-2.1-or-later; this port carries the
same license, and is compatible with distributing the whole AgainROM binary
under GPL-3.0-or-later. Every ported file under `pkg/video/smacker` carries a
header citing this origin; the full license text is `LICENSES/LGPL-2.1.txt`.
This package is not a research artifact: it is third-party derived code under
attribution, not evidence about ROM1's own Smacker usage.

`pkg/intmath/portable.go` holds the logarithm and the power the game rules
use, ported from the Go standard library's `math/pow.go`, `math/log10.go`,
`math/log_amd64.s` and `math/exp_amd64.s`, so that every platform computes the
same bits. The license is the retained `LICENSES/BSD-3-Clause.txt` (Copyright
2009 The Go Authors).

## Regenerating this file

When a compiled dependency is added:

1. Run `go list -m all` (and `go list -deps ./...`) to see the modules actually
   built into the binaries.
2. For each third-party module, add a row above with its module path, version,
   and SPDX license identifier, and place the module's full license text under
   `LICENSES/<SPDX-ID>.txt`.
3. Keep this list exactly in sync with `go.mod` / `go.sum` — no stale or missing
   entries (spec AC-3).

When a third-party algorithm is ported by hand instead of vendored as a
module, add a row to "Source-derived (ported) code" above, place its license
text under `LICENSES/`, and add an entry to the `portedSources` registry in
`internal/notices` so `TestPortedSourceNoticesPresent` keeps this section
honest the same way `TestNoticesMatchGoMod` keeps the module table honest.
