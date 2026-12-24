# Windows release

An immutable `vMAJOR.MINOR.PATCH` tag publishes Windows AMD64, macOS Intel and
macOS Apple Silicon ZIPs on GitHub Releases, with no separate checksum files. The tag must
match `cmd/againrom/VERSION` and name a
commit on `origin/main`. Create it only after the source commit has passed the
release gates. Never move a published tag. The starter keeps its own VERSION.
The map editor carries the game's version: `go run ./internal/versionres/cmd/versionres`
builds its version resource from `cmd/againrom/VERSION`, and its `-version` reads
that resource.

The Windows release workflow can also be dispatched from `main` with an existing
version tag. It builds that tagged commit, not the current branch. The three EXEs carry
the tagged source revision and their tracked Windows version resources.

The package contains the game, starter, map editor, the map tool `almtool`
(stamped with the revision, without a version of its own), README in English and Russian, license texts, third-party notices
and `BUILD-INFO.json`. No game data, saves, mods or local settings are copied.
Missing settings files use first-run defaults. The manifest records both program
versions (the map editor's is the game's), the complete source revision, tag, target and Go toolchain.

`scripts/package-windows.ps1` takes explicit binary and output directories, a
full revision and a version tag. The output must be new, its parent must exist,
and it cannot be inside a game install or traverse a reparse point. Existing
output is preserved. ZIP entries have fixed timestamps so unchanged inputs
produce unchanged bytes.

The build job has read permission. The publication job alone has write permission.
The macOS builds run through the reusable macOS workflow with CGO enabled on
`macos-15-intel` and `macos-15`. Both Mac packages include the game, starter, map editor and `almtool`.
`almtool` in every package is a small program that starts the game program
beside it, which carries the tool's code.

A Mac ZIP holds `againrom/AgainROM.app`, whose executable is the starter, with
the three programs in `Contents/MacOS` and links to them beside the bundle.
`Contents/Resources` holds `LICENSE`, `THIRD_PARTY_NOTICES.md` and `LICENSES/`,
which the starter's About page reads there; in the other packages it reads them
beside the starter.
`scripts/package-macos.py` signs the bundle ad hoc. With the repository secrets
`MACOS_CERTIFICATE_P12` (base64 of a Developer ID Application certificate and
its key), `MACOS_CERTIFICATE_PASSWORD` and `MACOS_SIGNING_IDENTITY` it signs
with that identity under the hardened runtime; with `APPLE_ID`, `APPLE_TEAM_ID`
and `APPLE_APP_PASSWORD` as well it notarizes and staples the application.
README describes the double click, the Terminal route and Gatekeeper quarantine
removal for a package without a Developer ID signature.

Publication waits for all three builds, creates a draft, uploads the three verified
ZIPs, then publishes it.
A retry may complete a matching draft or confirm a matching published release.
Conflicting identity, notes, unknown assets or different bytes stop publication
without overwriting the release. Failed uploads leave a draft for inspection.

The hosted runner checks version resources, executable stamps, the package
allowlist, private-file exclusion, extraction, repeatable ZIP bytes and invalid destinations.
It has no game install; these checks do not replace the installed release gates.
