**English** | [Русский](README.ru.md)

# AgainROM

AgainROM is a new engine for **Rage of Mages** (Allods, 1998) and **Rage of
Mages II: Necromancer**. You play the original games with your own copy, on
Windows, macOS or Linux.

It ships no game files. It reads the maps, graphics, sounds, music and movies
from a copy that you already own, and never changes them. The English and the
Russian releases of both games work.

The campaigns with their towns, shops, taverns, battles, spells and movies run
in both games, and so do saving and the multiplayer maps, alone or for two
players over the network. Each release brings more details in line with the
original; the
[release pages](https://github.com/againrom/againrom-engine/releases) say what
changed.

## What you need

- 64-bit Windows, macOS on Intel or Apple Silicon, or Linux x86_64. See
  [Install on Linux](#install-on-linux) for its system libraries.
- Your own lawful copy of each game you want to play. Both are sold digitally,
  for example on GOG. An install from the CD of Rage of Mages works too (see
  [An install from the CD](#an-install-from-the-cd)).

## Install on Windows

1. Download the Windows AMD64 ZIP from
   [GitHub Releases](https://github.com/againrom/againrom-engine/releases/latest).
   Unpack it into its own folder, for example `C:\Games\againrom`, not into the
   folder of the original game.
2. Run `starter.exe`. The programs carry no signature, so Windows may say that
   it protected your PC. For a download you trust, press **More info**, then
   **Run anyway**.
3. The first page asks where the game is. Click Rage of Mages or
   Rage of Mages II and choose the game folder, the one that holds `main.res`,
   or take the one the starter found.
4. The page now shows the logo of the game. Click it to play.

Both games stand on the first page, each with its own logo. A grey name is a
game with no folder yet; click it to name one. **Settings** shows the folder of
each game: change it, remove it, or take the next one when you named several of
one game. Its logo starts the one used last. **RU** and **EN** in the corner
change the words of the starter only.
The starter keeps every choice at once in `starter.ini` beside it; there is
nothing to save. The red seal and Escape lead one page back.

## Install on macOS

Neither game was released for macOS, and neither needs installing: a folder with
the game's archives is enough. For Rage of Mages, copy the files listed under
[Game files](#game-files-of-rage-of-mages) from a Windows install or the CD into
one folder on the Mac, or unpack them from
[the GOG installer](#the-gog-installer-on-macos-or-linux). For Rage of Mages II,
copy its `.res` files ([details](#rage-of-mages-ii)).

1. Download the macOS AMD64 ZIP for an Intel Mac, or the macOS ARM64 ZIP for
   Apple Silicon. Unpack it into a separate folder, not into the game folder.
2. The ZIP holds `AgainROM.app`. You may move it to Applications; it is
   complete on its own. These builds have no Developer ID signature or
   notarization, so macOS stops the first start. For a download you trust,
   open Terminal in the unpacked `againrom` folder and remove the quarantine
   attributes:

   ```sh
   xattr -dr com.apple.quarantine .
   ```

3. Double-click `AgainROM.app`; it opens the starter. Click your game
   and choose the game folder, the one that holds `main.res`. Then click the
   logo of the game.

The starter started from the application keeps `starter.ini`, game preferences
and `saves/` in `~/Library/Application Support/Againrom`. Put mods into the
`mods` folder beside `AgainROM.app`; if you move the application, move `mods`
with it. See [Mods](#mods).

`starter`, `againrom` and `almtool` beside the application are links to the
programs inside it, for Terminal. `./starter` and
`./againrom -assets "/path/to/game folder"` keep their settings and saves in
that folder, not in the application's. The ZIP holds no game assets or player
profiles.

## Install on Linux

Neither game needs installing: a folder with the game's archives is enough. For
Rage of Mages, copy the files listed under
[Game files](#game-files-of-rage-of-mages) from a Windows install or the CD into
one folder on Linux, or unpack them from
[the GOG installer](#the-gog-installer-on-macos-or-linux). For Rage of Mages II,
copy its `.res` files ([details](#rage-of-mages-ii)).
File names are found in any letter case, so nothing needs renaming.

1. Download the Linux x86_64 AppImage or tar.gz from
   [GitHub Releases](https://github.com/againrom/againrom-engine/releases/latest).
2. For the AppImage, make it executable and run it:

   ```sh
   chmod +x againrom-*-linux-x86_64.AppImage
   ./againrom-*-linux-x86_64.AppImage
   ```

   For the tar.gz, unpack it into a separate folder and run `./starter` in
   its `againrom` folder. The archive preserves executable permissions.
3. Click your game and choose the game folder, then click its logo.
   Install `zenity` or `kdialog` for the folder browser; zenity takes priority.
   Without either, the click opens the **Settings** page with the folder of the
   game ready to type or paste (Ctrl+V): give the absolute path and press Enter.

The AppImage keeps `starter.ini`, game preferences and `saves/` in
`$XDG_CONFIG_HOME/Againrom`, or `~/.config/Againrom` when that variable is
unset. Existing settings are kept; explicit paths chosen in the starter still
apply. Put mods into a `mods` folder beside the AppImage file; see
[Mods](#mods). With the tar.gz, settings, mods and the player profile use the
same layout beside the programs as on Windows.
Install X11 or XWayland for the display. Ebitengine loads these libraries from
the system; install their distribution packages:

- OpenGL: `libGL`, `libOpenGL`, `libGLX` or `libEGL`.
- X11: `libX11`, `libXcursor`, `libXext`, `libXi`, `libXinerama`, `libXrandr`
  and `libXrender`.
- Sound: PulseAudio or PipeWire's PulseAudio service. Without a
  reachable server, sound falls back to `libasound.so.2` (ALSA).

## Game files of Rage of Mages

AgainROM reads these files from one game folder:

| file | what it gives |
|---|---|
| `main.res`, `graphics.res`, `scenario.res`, `world.res`, `movies.res` | the game itself; without any one of them AgainROM does not start |
| `sfx.res` | sounds |
| `speech.res` | voiced lines |
| `patch.res` | a few menu captions |
| `Allods/MUSIC.RES` | music |
| `Allods/VIDEO4.RES`, `Allods/VIDEO8.RES` | the intro and the mission movies |

A missing optional file only turns its part off. `rom.exe` and the other files
of the folder are not needed. The music and movie archives may lie in `Allods` or
beside the others; where both hold one, `Allods` is read.

### An install from the CD

The CD installer leaves the music and the movies on the disc, and AgainROM reads
only the game folder. Copy `MUSIC.RES`, `VIDEO4.RES` and `VIDEO8.RES` from the
`Allods` folder on the disc into the game folder, or into a folder named `Allods`
inside it.
A digital copy, for example from GOG, already holds that folder.

### The GOG installer on macOS or Linux

The GOG installer is a Windows program.
[innoextract](https://constexpr.org/innoextract/) unpacks it on macOS and Linux
without running it:

```sh
innoextract --include app -d rom setup_rage_of_mages_2.1.0.3.exe
```

The folder `rom/app` is then the game folder, `Allods` included. This was checked
with innoextract 1.9 and the installer of the first game only: the 11 files equal
those of the same release installed on Windows.

## Rage of Mages II

Give the starter the folder with the game's `.res` files. The whole install
folder copied from Windows works, and so do the archives alone, on Windows, macOS
and Linux.

The folder must hold `main.res`, `graphics.res`, `scenario.res`, `world.res`
and `movies.res`. No other file of the install is needed, and no `.exe` or
`.dll`. `sfx.res`, `speech.res`, `patch.res`, `music.res` and `video.res` lie in
the same folder, and a missing one only turns its part off. Take all the archives
from one game: AgainROM refuses a `main.res` of one game beside a `world.res` of
the other when it knows that `main.res`.

## Starter settings

**Settings** on the first page holds the folders of the games and what is changed
most often, **more settings** all the rest. Point at a line and the page says
what it does. Click a number to type it, or press the signs beside it. The ones
a player needs most:

| setting | what it does |
|---|---|
| Sound, Volume 0-100 | sound on or off, and its loudness |
| Movies, Mission movies | play the intro, and the movies of the missions |
| Saves folder | where saves go; empty means the default (see [Saves](#saves)) |
| In a window | start in a window; Alt+Enter switches in the game |
| Debug mode of the map in network games | when you host: every player may open the mode with Ctrl+Shift+F9 |
| Close after Play | close the starter when the game starts |
| Starter language | the words of the starter; the games keep their own |

Ctrl+Shift+F9 in a mission shows what every creature does and where the triggers
of the map lie; the same key hides it. In a network game it works only if the
host has switched it on in his starter, and each player sees his own creatures
alone.

## Saves

AgainROM writes saves in the original game's format. A save with numbers or mod
items that this format cannot hold is written in an extended form, usually with
the ending `.savx`, which the original does not read.

**Load Game** lists your AgainROM saves first, then the saves the original game
made in its own install folder. AgainROM loads those and never changes or
deletes them.

The game also saves by itself: when a mission starts, and every five minutes in
three slots that take turns. **Timed autosave** in Game Options changes this.
F2 makes a quick save and F3 loads it.

From version 1.0.0 on, a save made without mods opens in every later 1.x
version. Older saves and saves made with mods are not part of this promise. A
save made with a mod still opens when that mod has changed or is off, and the
game lists what that took.

Your saves lie in the `saves` folder beside the program. If you unpacked
AgainROM inside a game's install folder, they lie in `Againrom/saves` there, or,
when that folder is read-only, in `Againrom/saves` of the user configuration
directory: `%APPDATA%` on Windows, `~/Library/Application Support` on macOS,
`$XDG_CONFIG_HOME` or `~/.config` on Linux. `AgainROM.app` and the Linux AppImage
keep them as [Install on macOS](#install-on-macos) and
[Install on Linux](#install-on-linux) say.

## Multiplayer

Both games have multiplayer maps, for you alone or for two players over the
network, each with his own hero. One player hosts and the other joins:

1. Press **Multiplayer** in the main menu, choose a character or **New
   Character**, and press **Accept**, then **Ok** in Select Connection.
2. TCP/IP Settings asks for an address.
   - To play alone, leave it blank and press **Ok**, then **Create**, and choose
     a map.
   - To host, type `0.0.0.0` and press **Ok**, then **Create**, and choose a map.
     The next window lists the map and the players. **Create** there starts the
     map, also when nobody has joined yet.
   - To join, type the host's address and press **Ok**, then **Join**. The button
     looks dark but works. You can join before the map starts or while it runs.

**Server** in the main menu is a shorter way to host: after the address it goes
straight to the choice of the map.

The host needs no separate server program: his own game takes the other player.
He must allow TCP port 7410 in his firewall. When the other player is not in the
same local network, the host's router must also pass that port on to his
computer. For another port, both type it after the address, for example
`0.0.0.0:7500`.

Both players need the same game in the same language, the same unchanged
game files, the same version of AgainROM, and the same mods in the same
versions, order and settings. If something differs, the connection window
says what. If the other player lacks the host's map, he receives it from
the host.

A player who leaves or loses the connection can join again with his character,
and the host plays on meanwhile. When the host leaves, the game ends for both.
The host disconnects a player with the X before his name in the **Diplomacy**
window of the game menu, or with the chat line `#disconnect` and his name
(`#kick` does the same). That player reads why, and may join again. A multiplayer
game has no saves; each player's character is stored on his own computer.

The original games cannot join a game of AgainROM, and AgainROM cannot join
theirs. There are no games for more than two players, no dedicated server and no
list of open games.

## Mods

Mods live in the `mods` folder beside what you start: beside `starter` on
Windows and in the Linux tar.gz, beside `AgainROM.app` on macOS, beside the
AppImage file on Linux. Each mod is one folder or one `.res` file. The Windows,
macOS and tar.gz packages bring one ready mod, **Experience for kills**,
switched off; unpacking an update over an old copy replaces its files and leaves
your other mods alone. The AppImage brings none.

On macOS and with the AppImage the `mods` folder of the player profile (see the
install sections) is used instead while there is no `mods` folder beside, or it
holds no mod of yours and the profile's folder holds some. A folder you choose on
the **Modules** page always wins. If the page says macOS runs AgainROM from a
hidden copy, move `AgainROM.app` to another folder in the Finder and start it
again.

Open **Modules**, choose the game, tick a mod and press **set up**
for its own options. Each game keeps its own list. The logos start the games with
their mods, or without any while **Plain game, no modules** is chosen. **rescan**
finds a mod you added while the starter was open. A mod that does not fit the
game or another mod says so in red. **Missions** starts a mission of a mod.

A save made with mods remembers them, and still loads when they were changed,
switched off or removed. The game then lists what was lost and what waits in the
save for its mod. A save made without mods loads with any.

## Map editor

Press **Editor** (**Редактор**) in the starter and, when it knows both games,
click the logo of the game to edit. It opens and makes maps of both games, F5 plays the open map, and
F1 lists the keys. Without the starter, run `againrom.exe --editor`, or
`./againrom --editor` on macOS and Linux.
[MODS.md](https://github.com/againrom/againrom-engine/blob/main/docs/mods/MODS.md)
describes the editor and how a mod is made.
New to it? Start with [your first map](https://github.com/againrom/againrom-engine/blob/main/docs/mods/FIRST-MAP.md) and [your first mod](https://github.com/againrom/againrom-engine/blob/main/docs/mods/FIRST-MOD.md).

## Differences from the original

AgainROM aims to play as the original does. A player notices these differences:

- The bare 0 key pauses a mission, not Space. You can give orders while it stands.
- F2 and F3 are quick save and quick load.
- **Keys** in the menu of a mission lets you choose your own keys.
- The mouse wheel zooms the mission map, and Home returns to the usual size.
- Holding Z outlines the sacks on the ground.
- A mission entered from a town can be abandoned: **Abandon mission** under End
  Quest returns the party to the town as it was when it left.
- The game window can be resized.
- Item bonuses can raise a skill or a characteristic above 100. Training still
  stops at 100, or at the limit a mod sets.

## Problems

When you report a problem, say which game and release you use (English or
Russian), what you did, and attach the save if the problem is in one.

If the game, the map editor or the starter stops because of an internal fault,
a text report stays in the `crashes` folder beside your saves; attach it to your
report. The starter names the file and opens its folder, and a game started
without the starter says where it is at the next start.

Requests about pirated copies of the game are closed without reply.

## Building from source

You need Go, at the version named in `go.mod`. macOS builds also need Xcode
Command Line Tools and `CGO_ENABLED=1`. Linux builds use `CGO_ENABLED=0` and need
no C compiler, only the libraries of [Install on Linux](#install-on-linux).

```
go build ./...
go run ./cmd/againrom -assets "C:\path\to\Rage of Mages"
go test ./...
```

The tests need no game install.

- `docs/engine/ARCHITECTURE.md` describes the code.
- `docs/engine/PROVENANCE.md` describes how the original game's behaviour was
  established without copying its code or data.
- `docs/divergences/` is the ledger of every known difference from the original.
- [`docs/engine/windows-release.md`](docs/engine/windows-release.md) describes
  the release packaging.

## Legal

- This project is not affiliated with or endorsed by Nival Interactive, Buka,
  Monolith, 1C or any other rights holder.
- "Rage of Mages", "Allods" and the Russian title of the game are trademarks
  of their owners. They are used here only to describe compatibility.
- No original game data, executable or asset is distributed with this
  project. A lawfully owned copy of the game is required to run it. Naming a store is
  not an endorsement of it.
- The game's behaviour was established by reverse engineering a lawfully owned
  copy for interoperability, in a separate research process. Its public
  findings are the `knowledge/` snapshot.
- Copyright of the project's own code: the AgainROM authors.

## License

GPL-3.0-or-later (`LICENSE`). Open-source libraries compiled into the game are
listed in `THIRD_PARTY_NOTICES.md`, with their license texts under
`LICENSES/`.
