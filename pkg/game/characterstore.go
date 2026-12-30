package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"againrom/pkg/data"
	"againrom/pkg/formats/a2c"
	"againrom/pkg/formats/alch"
	"againrom/pkg/hostfile"
	"againrom/pkg/mapload"
	"againrom/pkg/namefold"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// characterFolder is the player profile's folder of character files.
const characterFolder = "characters"

// maxCharacterRead bounds the bytes a listing reads of one file; the
// decoders need only the header.
const maxCharacterRead = 1 << 16

// maxCharacterFile bounds a whole file a map entry reads: six sections of
// at most a2c.MaxBody bytes each fit below it.
const maxCharacterFile = 1 << 20

// CharacterStore is the player profile's character folder. Each game's
// files are in the subfolder its row names; the install is never read
// (DIV-5194).
type CharacterStore struct {
	Dir string
	// profile admits deletion beneath a profile that sits inside an install.
	profile *runtimeProfileAccess
	Now     func() time.Time
}

// characterStoreRow is one game's row of the character store.
type characterStoreRow struct {
	// dir is the game's subfolder of the character folder.
	dir string
	// ext is the extension of the original's file, in any letter case; the
	// extended form has its own (extended).
	ext string
	// graph is that the file holds the hero's whole record, not his named
	// facts alone.
	graph bool
	// name decodes a file's name, or refuses the file.
	name func([]byte) ([]byte, error)
	// fileName is the at-th name a new file may take, or false past the
	// last; record is the file of c: a new file under that name when c holds
	// no loaded document, else the loaded document with the fields the row
	// writes replaced.
	fileName func(at int) (string, bool)
	record   func(f *FrontEnd, c storedCharacter, at int) ([]byte, error)
	// read decodes a whole file as the character a map entry takes.
	read func(f *FrontEnd, b []byte) (storedCharacter, error)
	// lock is that a running session refuses a second entry of the same
	// character file: the second game's in-process join holds one character
	// at a time (R2-SESSION-776).
	lock bool
	// grades is that the file holds the character's kill grades.
	grades bool
	// purse is that a change of gold writes the file at once
	// (R2-ENGINE-4444).
	purse bool
}

// characterStats are the generator's four statistics in the order both
// character files store them: Body, Reaction, Mind, Spirit.
var characterStats = [4]int{chargenStatBody, chargenStatReaction, chargenStatMind, chargenStatSpirit}

// secondCharacterMoney is section E's money in a new file (R2-ENGINE-1853).
const secondCharacterMoney = 1000

// lastCharacterName bounds the at a file name builder is asked for.
const lastCharacterName = 9999

// characterFile is one listed file.
type characterFile struct {
	File string
	Name []byte
	Time time.Time
}

// newestFirst orders files by last write time, newest first, then in find
// order for equal timestamps (MENU-555, R2-ENGINE-5467).
func newestFirst(a, b characterFile) int {
	return b.Time.Compare(a.Time)
}

// firstCharacterFiles reads the AlCh files (MENU-168, HERO-213).
var firstCharacterFiles = characterStoreRow{dir: "rom1", ext: ".chr", graph: true,
	name: func(b []byte) ([]byte, error) {
		h, err := alch.ReadHeader(b)
		if err == nil {
			err = h.ListedUnder(alch.SessionKey)
		}
		return h.Name, err
	},
	// MENU-487
	fileName: func(at int) (string, bool) { return fmt.Sprintf("game%04d.chr", at), at <= lastCharacterName },
	record:   firstCharacterRecord, read: firstStoredCharacter}

// secondCharacterFiles reads the .a2c files (R2-SESSION-022, R2-ENGINE-1840).
var secondCharacterFiles = characterStoreRow{dir: "rom2", ext: ".a2c",
	name: func(b []byte) ([]byte, error) {
		id, err := a2c.ReadIdentity(b)
		if err == nil {
			err = id.ListedUnder(a2c.SessionKey)
		}
		return id.Name, err
	},
	// The name is the identity pair's two numbers, as the original's; the
	// pair is (1, at) in place of a counter reading.
	fileName: func(at int) (string, bool) { return fmt.Sprintf("1%d.a2c", at), at <= lastCharacterName },
	record:   secondCharacterRecord, read: secondStoredCharacter, lock: true, grades: true, purse: true}

// firstCharacterRecord is the AlCh file's four statistics over the loaded
// document. A new file is the short form with flags 5, the name, the class
// and sex bits, the statistics, the skill slot and the face (HERO-241).
// A rewrite with items is the long form: money, the counts, the worn entries
// and the archived hero over the loaded long form's other rows (HERO-247,
// ITEM-281, PARTY-CARRY-005). A rewrite without them changes the name alone.
func firstCharacterRecord(f *FrontEnd, c storedCharacter, _ int) ([]byte, error) {
	file := alch.Character{Name: []byte(c.result.Name), Flags: newFirstCharacterFlags}
	if c.doc != nil {
		var err error
		if file, err = alch.Read(c.doc); err != nil {
			return nil, err
		}
		file.Name = []byte(c.result.Name)
	} else {
		file.Store74 = uint32(chargenChoiceIndex(c.result, chargenChoiceSex))<<7 | uint32(chargenChoiceIndex(c.result, chargenChoiceClass))<<6
		binary.LittleEndian.PutUint32(file.Store90[:], uint32(skillSlot(c.result)))
		binary.LittleEndian.PutUint32(file.Store90[4:], uint32(f.generatedFace(c.result)))
	}
	if c.doc == nil || c.items != nil {
		stats, err := recordStats(c.result)
		if err != nil {
			return nil, err
		}
		file.Stats = stats
	}
	if c.items != nil {
		var archive []byte
		if c.hero != nil {
			archive = firstArchive(*c.hero, f.Table)
		}
		var long alch.Long
		var err error
		if file.Flags&alch.FlagShort == 0 && len(file.Long) > 0 {
			if long, err = alch.ReadLong(file.Long); err != nil {
				return nil, err
			}
		}
		file.Flags &^= alch.FlagShort
		if file.Long, err = alch.WriteLong(firstLong(long, file, sim.PurseWord(c.purse), c.tally, c.items, archive, f.Table)); err != nil {
			return nil, err
		}
	}
	return alch.Write(file)
}

// renameNumber is the number the typed digits start with, 0 outside 1 to 16.
func renameNumber(digits string) uint8 {
	n := 0
	for _, r := range strings.TrimLeft(digits, " ") {
		if r < '0' || r > '9' || n > 16 {
			break
		}
		n = n*10 + int(r-'0')
	}
	if n > 16 {
		return 0
	}
	return uint8(n)
}

// clanNumber splits a typed clan at its mark: the clan, and the number asked
// for, nil without a mark (R2-SESSION-670, R2-ENGINE-5860).
func clanNumber(typed string) (string, *uint8) {
	clan, digits, marked := strings.Cut(typed, ui.RenameNumberMark)
	if !marked {
		return clan, nil
	}
	n := renameNumber(digits)
	return clan, &n
}

// secondCharacterRecord is the .a2c file's E statistics, counts, money, spells and
// skill experience over the loaded document; with items, D and F are the worn and
// carried records and A +0x2f is the server's 4; every other section and
// field is kept, but C takes the session's keys, B its kill grades and E +8 the
// points of a session that keeps a score (R2-SESSION-416, R2-SESSION-517,
// R2-SESSION-671). A new file is A with the identity pair, the name, the start unit row of the chosen sex and
// class, the figure's face, the chosen skill slot and +0x2f = 5, B and C
// empty, D the generator's hero's worn records and E with the start money, the
// four statistics and the generator's skill experience (R2-SESSION-670,
// R2-SESSION-672, R2-ENGINE-5226, DIV-5241).
func secondCharacterRecord(f *FrontEnd, c storedCharacter, at int) ([]byte, error) {
	var file a2c.Character
	if c.doc == nil {
		rows := data.StartRows()
		unit := slices.Index(rows[:], f.generatorTemplateName(c.result))
		if unit < 0 {
			return nil, fmt.Errorf("no start unit row for the generated character")
		}
		name, clan, _ := strings.Cut(c.result.Name, ui.ClanSeparator)
		clan, number := clanNumber(clan)
		if clan != "" {
			name += ui.ClanSeparator + clan
		}
		a := a2c.A{ID0: 1, ID1: uint32(at), ListKey: a2c.ListKeyAny, Name: []byte(name), Unit: byte(unit) << 6}
		a.Rest[0], a.Rest[1], a.Rest[2] = uint8(f.generatedFace(c.result)), skillSlot(c.result), newSecondCharacter
		if number != nil {
			a.Rest[3] = *number
		}
		worn, _, err := secondRecords(f.generatedItems(c.result))
		if err != nil {
			return nil, err
		}
		file = a2c.Character{
			A:       a,
			Kills:   make([]byte, a2c.KillsSize),
			Hotkeys: make([]byte, a2c.HotkeysSize),
			Worn:    worn,
			E:       a2c.E{Money: secondCharacterMoney, SkillXP: f.generatedSkillXP(c.result)},
		}
	} else {
		var err error
		if file, err = a2c.Read(c.doc); err != nil {
			return nil, err
		}
		file.A.Name = []byte(c.result.Name)
		if c.number != nil {
			file.A.Rest[3] = *c.number
		}
		file.E.Money = sim.PurseWord(c.purse)
		file.E.Player[0], file.E.Player[1], file.E.Player[3] = c.tally.Monsters, c.tally.Players, c.tally.Deaths
		if c.points != nil {
			file.E.Player[2] = uint32(*c.points)
		}
		if c.kills != nil {
			file.Kills = c.kills(file.Kills)
		}
		if c.hero != nil {
			file.E.Spells = c.spells & storedSpells(f.Table)
		}
		if c.keys != nil && c.hero != nil {
			file.Hotkeys = c.keys
		}
		for i := range file.E.SkillXP {
			xp := c.skillXP[data.SkillBlade+int32(i)]
			if xp < 0 {
				return nil, fmt.Errorf("skill %d experience %d is out of range", i+1, xp)
			}
			file.E.SkillXP[i] = uint32(xp)
		}
		if c.items != nil {
			if file.Worn, file.Bag, err = secondRecords(c.items); err != nil {
				return nil, err
			}
			file.A.Rest[2] = writtenSecondCharacter
		}
	}
	stats, err := recordStats(c.result)
	if err != nil {
		return nil, err
	}
	for i, v := range stats {
		file.E.Base[i] = uint8(v)
	}
	return a2c.Write(file)
}

// recordStats are res's four statistics in characterStats order, refusing
// one past the byte both files' readers accept.
func recordStats(res ui.ChargenResult) ([4]uint32, error) {
	var stats [4]uint32
	for i, row := range characterStats {
		v := chargenStatValue(res, row)
		if v < 0 || v > maxStoredStat {
			return stats, fmt.Errorf("statistic %d is %d, outside 0..%d", i, v, maxStoredStat)
		}
		stats[i] = uint32(v)
	}
	return stats, nil
}

func (s CharacterStore) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// path is the game's folder of the store.
func (s CharacterStore) path(row characterStoreRow) string {
	if s.Dir == "" {
		return ""
	}
	return filepath.Join(s.Dir, row.dir)
}

// listCharacters reads dir's regular files with the row's extension and
// answers those the row's decoder accepts, in the row's order, and the count
// it left out. An absent folder lists nothing. It writes nothing.
func listCharacters(dir string, row characterStoreRow) ([]characterFile, int, error) {
	return listProfileFiles(profileListing[characterFile]{dir: dir, exts: []string{row.ext, row.extended()}, regular: true, order: newestFirst,
		read: func(dir string, e os.DirEntry) (characterFile, bool, error) {
			file, err := readCharacter(filepath.Join(dir, e.Name()), row)
			return file, err == nil, err
		}})
}

func readCharacter(path string, row characterStoreRow) (characterFile, error) {
	b, info, err := readCharacterBytes(path, maxCharacterRead, false)
	if err != nil {
		return characterFile{}, err
	}
	if b, err = characterHead(b); err != nil {
		return characterFile{}, err
	}
	name, err := row.name(b)
	if err != nil {
		return characterFile{}, err
	}
	return characterFile{File: filepath.Base(path), Name: name, Time: info.ModTime()}, nil
}

// readCharacterBytes reads at most limit bytes of the regular file at path;
// with whole set a longer file is refused.
func readCharacterBytes(path string, limit int64, whole bool) ([]byte, os.FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !hostfile.IsFile(info) {
		return nil, nil, fmt.Errorf("character file is not a regular file")
	}
	if whole && info.Size() > limit {
		return nil, nil, fmt.Errorf("character file is larger than %d bytes", limit)
	}
	b, err := io.ReadAll(io.LimitReader(f, limit))
	return b, info, err
}

// characterFileError is a character file the player cannot use, in his
// language; the technical cause stays in the chain.
type characterFileError struct {
	text string
	err  error
}

func (e *characterFileError) Error() string { return e.text }
func (e *characterFileError) Unwrap() error { return e.err }

// characterFileFailure words a character-file failure for the player; an
// error that already has its own player words stays as it is.
func (f *FrontEnd) characterFileFailure(name string, err error) error {
	if err == nil {
		return nil
	}
	var own *characterFileError
	var wr *words.Refusal
	if errors.As(err, &own) || errors.Is(err, ErrModMark) || errors.As(err, &wr) {
		return err
	}
	fmt.Fprintln(os.Stderr, "againrom: character file:", err)
	text := words.Said(f.Words.Engine, words.Refuse("characters.unusable", name))
	return &characterFileError{text: text, err: err}
}

// readStoredCharacter reads the listed file name of the game's row in store
// as the character a map entry takes.
func (f *FrontEnd) readStoredCharacter(store CharacterStore, row characterStoreRow, name string) (storedCharacter, error) {
	if row.read == nil {
		return storedCharacter{}, &characterFileError{text: f.Words.Engine.Text("characters.unstored")}
	}
	path, err := characterFilePath(store.path(row), name, row, f.characterFences(), store.profile)
	if err != nil {
		return storedCharacter{}, err
	}
	b, _, err := readCharacterBytes(path, maxCharacterFile, true)
	if err != nil {
		return storedCharacter{}, err
	}
	return f.decodeCharacter(row, b)
}

// enteringCharacter is readStoredCharacter for a map entry, which refuses what
// the list still shows (refuseCharacter).
func (f *FrontEnd) enteringCharacter(file sessionFile) (storedCharacter, error) {
	c, err := f.readStoredCharacter(file.store, file.row, file.name)
	if err == nil {
		err = f.refuseCharacter(c)
	}
	return c, f.characterFileFailure(file.name, err)
}

// refuseCharacter is the refusal of a file no map entry takes: one past the
// profile's limit (R2-SESSION-775) or with no worn section (R2-SESSION-891).
func (f *FrontEnd) refuseCharacter(c storedCharacter) error {
	original, err := characterHead(c.doc)
	if err != nil {
		return err
	}
	if !f.fits(original) {
		return fmt.Errorf("character file is larger than %d bytes", f.Base().Profile.CharacterFileLimit)
	}
	if c.noWorn {
		return errors.New("character file has no worn items section")
	}
	return nil
}

// characterFilePath is the listed file name inside dir, or a refusal.
func characterFilePath(dir, name string, row characterStoreRow, fences []string, profile *runtimeProfileAccess) (string, error) {
	if dir == "" || !row.names(name) {
		return "", fmt.Errorf("invalid character file name")
	}
	return listedFilePath(dir, name, fences, profile.within(dir))
}

// characterFences are the install roots no character file is written in.
func (f *FrontEnd) characterFences() []string {
	if f.Archives.Root == "" {
		return nil
	}
	return []string{f.Archives.Root}
}

func holdCharacter(path string) (func(), error) {
	held, err := hostfile.Hold(path)
	if errors.Is(err, errors.ErrUnsupported) {
		return func() {}, nil
	}
	if err != nil {
		return nil, err
	}
	return func() { _ = held.Close() }, nil
}

func (f *FrontEnd) checkCharacterDocument(current, expected []byte) error {
	if !slices.Equal(current, expected) {
		return errors.New(f.Words.Engine.Text("characters.changed"))
	}
	return nil
}

// storeCharacter writes res as a new file of the game's row in store.
func (f *FrontEnd) storeCharacter(store CharacterStore, res ui.ChargenResult) (string, error) {
	name, _, err := f.writeCharacter(filesOf(f.Archives.Game()).characters, store, storedCharacter{result: res}, "")
	return name, err
}

// writeCharacter writes the record of c as a file of row in store and
// answers its name and bytes. With file empty it is a new file under the
// lowest name the row's file name builder gives that no entry holds: an
// existing file is never replaced, a file that takes the name before
// publication refuses the write, and no free name refuses it with the
// engine's words. Otherwise the record replaces the listed file named file
// whole, and the file takes the extension of its form. One file is renamed
// and replaced, the rename first where the new form is the extended one, so
// a stop between the two leaves one readable file and the original's
// extension never names an extended form.
func (f *FrontEnd) writeCharacter(row characterStoreRow, store CharacterStore, c storedCharacter, file string) (string, []byte, error) {
	dir, fences := store.path(row), f.characterFences()
	if dir == "" || row.record == nil {
		return "", nil, errors.New(f.Words.Engine.Text("characters.unstored"))
	}
	if _, err := namedSaveDirectory(dir, fences, store.profile); err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", nil, err
	}
	identity, err := resolveSaveDirectory(dir)
	if err != nil {
		return "", nil, err
	}
	name, at, overwrite, read := file, 0, hostfile.Replace, hostfile.StateOf(c.doc)
	release := func() {}
	check := func() error {
		current, _, err := readCharacterBytes(filepath.Join(identity.path, name), maxCharacterFile, true)
		if err != nil {
			return err
		}
		return f.checkCharacterDocument(current, c.doc)
	}
	if file != "" {
		path, err := characterFilePath(dir, file, row, fences, store.profile)
		if err != nil {
			return "", nil, err
		}
		release, err = holdCharacter(path)
		if err != nil {
			return "", nil, err
		}
		defer release()
		if err := check(); err != nil {
			return "", nil, err
		}
	} else {
		overwrite, read = hostfile.Refuse, nil
		for ; ; at++ {
			next, ok := row.fileName(at)
			if !ok {
				return "", nil, errors.New(f.Words.Engine.Text("characters.full"))
			}
			_, err := os.Lstat(filepath.Join(identity.path, next))
			if errors.Is(err, os.ErrNotExist) {
				_, err = os.Lstat(filepath.Join(identity.path, next+row.extended()[len(row.ext):]))
			}
			if errors.Is(err, os.ErrNotExist) {
				name = next
				break
			} else if err != nil {
				return "", nil, err
			}
		}
	}
	data, extended, err := f.characterDocument(row, c, at)
	if err != nil {
		return "", nil, err
	}
	was := name
	if extended && !namefold.HostEqual(filepath.Ext(name), row.extended()) {
		if name, err = moveCharacter(identity.path, name, row.extended()); err != nil {
			return "", nil, err
		}
	}
	_, err = hostfile.Commit(hostfile.Set{
		Files: []hostfile.File{{Path: filepath.Join(identity.path, name), Data: data, Overwrite: overwrite, Was: read}},
		Dir:   identity.path, Temp: ".againrom-character-*.tmp", Sync: true, Ops: osNamedSaveFiles{},
		Check: func(step hostfile.Step, _ int) error {
			if step != hostfile.StepPublish {
				return nil
			}
			current, err := resolveSaveDirectory(dir)
			if err != nil {
				return err
			}
			if !os.SameFile(identity.info, current.info) {
				return fmt.Errorf("character folder changed")
			}
			_, err = namedSaveDirectory(current.path, fences, store.profile)
			// Windows replaces no file that is open, the held one included.
			release()
			return err
		},
		Changed: func(int) error { return errors.New(f.Words.Engine.Text("characters.changed")) },
		Words: hostfile.Words{
			Create:       "create temporary character file: %w",
			Write:        "write temporary character file: %w",
			Sync:         "synchronize temporary character file: %w",
			Close:        "close temporary character file: %w",
			Publish:      "publish character file %s: %w",
			NoCommit:     "publish character file %s returned without committing a final path",
			Cleanup:      "remove failed temporary character file %s: %w",
			CloseCleanup: "close failed temporary character file during cleanup: %w",
		},
	})
	if err != nil {
		if name != was {
			_, back := osNamedSaveFiles{}.Publish(filepath.Join(identity.path, name), filepath.Join(identity.path, was))
			err = errors.Join(err, back)
		}
		return "", nil, err
	}
	if !extended && !namefold.HostEqual(filepath.Ext(name), row.ext) {
		// The extended extension reads either form, so a refused rename is
		// left for the next write.
		if plain, err := moveCharacter(identity.path, name, row.ext); err == nil {
			name = plain
		}
	}
	return name, data, nil
}

// ConfigureCharacters gives the character list page the game's character
// files from store: each row is a file's name, the message counts the files
// left out, and Delete removes the chosen file through the Load page's
// delete path. The maps received into the store's profile are listed too.
func (f *FrontEnd) ConfigureCharacters(app *ui.App, store CharacterStore) {
	if f.Archives != nil {
		f.listKeptMaps(store)
		app.SetCharacterFiles(f.characterFiles(store))
	}
}

// characterSheet is stored character c as the character page shows it: the
// purse and the file's tally, the statistics card and figure of the party
// member the map entry would make of it.
func (f *FrontEnd) characterSheet(c storedCharacter) ui.CharacterSheet {
	s := ui.CharacterSheet{Counts: [4]int64{c.purse, int64(c.tally.Monsters), int64(c.tally.Players), int64(c.tally.Deaths)}}
	party := f.storedParty(c)
	if len(party) == 0 {
		return s
	}
	member := party[0]
	s.Subject = partyPanelSubject(member, f.Table, f.Words)
	s.Subject.Unplaced = true
	if f.Archives != nil {
		if doll, _ := composeUnitFigure(f.Archives.Containers, mapload.WithFaces(mapload.RecordEquipment(member), member.WornItems, f.Table), memberFigureID(member), figureLayersFor(member.Positions, f.Table)...); doll != nil {
			s.Doll = doll
		}
	}
	return s
}

// characterFiles is the page's store over the game's row of store.
func (f *FrontEnd) characterFiles(store CharacterStore) ui.CharacterFiles {
	files := filesOf(f.Archives.Game())
	row := files.characters
	dir := store.path(row)
	selector := f.textSelector()
	left := f.Words.Engine.Text("characters.left")
	fences := f.characterFences()
	carried := sessionCarries{}
	locks := characterLocks{}
	identities := map[string]string{}
	boundsFor := func(character string) levelBounds {
		if c, err := f.readStoredCharacter(store, row, character); err == nil {
			return f.levelBounds(c)
		}
		return levelBounds{}
	}
	out := ui.CharacterFiles{
		List: func() ([]ui.SaveEntry, string) {
			files, skipped, err := listCharacters(dir, row)
			if err != nil {
				return nil, err.Error()
			}
			rows := make([]ui.SaveEntry, len(files))
			for i, file := range files {
				rows[i] = ui.SaveEntry{Name: file.File, Label: asciiLabel(file.Name, selector)}
			}
			if skipped == 0 {
				return rows, ""
			}
			return rows, fmt.Sprintf(left, skipped)
		},
		// A character row opens the game's multiplayer map choice within the
		// character's level bounds, and the chosen map is entered with that
		// character (DIV-5196, DIV-2369).
		Maps: func(character string) []ui.MapChoiceItem {
			items, _ := f.MultiplayerMapChoice(boundsFor(character))
			return items
		},
		MapsFeed: func(character string) ui.MapChoiceFeed {
			return f.multiplayerMapFeed(boundsFor(character), store)
		},
		Enter: func(character, source string) (ui.MapOpener, error) {
			s, err := f.newMapSession(sessionFile{store: store, row: row, name: character, carried: carried, locks: locks}, source)
			if err != nil {
				return nil, err
			}
			return f.sessionOpener(s)
		},
	}
	// An options file that cannot be read gives an empty field.
	out.Address, _ = f.Options.NetAddress()
	if f.Options.Path != "" {
		out.KeepAddress = f.Options.SetNetAddress
	}
	// Create hosts a network game the second player joins over TCP; Join
	// joins one. Both enter the map with their own character file.
	out.Host = func(character, source, address string) (ui.NetGame, error) {
		return f.hostGame(sessionFile{store: store, row: row, name: character, locks: locks}, source, address)
	}
	out.Join = func(character, address string) (ui.NetGame, error) {
		return f.joinGame(sessionFile{store: store, row: row, name: character, locks: locks, identities: identities}, address)
	}
	out.Sheet = func(character string) (ui.CharacterSheet, bool) {
		c, err := f.readStoredCharacter(store, row, character)
		if err != nil {
			return ui.CharacterSheet{}, false
		}
		return f.characterSheet(c), true
	}
	// Rename keeps the name's first part and stores the typed clan after it,
	// encoded as a save label is, and the number a mark cuts off
	// (R2-ENGINE-5860). The items are not read back into the rewrite, so the
	// item sections keep their bytes. The file keeps its time, which orders
	// the list: the row changes where it stands.
	out.Rename = func(character, typed string) error {
		c, err := f.readStoredCharacter(store, row, character)
		if err != nil {
			return err
		}
		if limit, runes := f.Base().Profile.RenameLimit, []rune(typed); limit > 0 && len(runes) > limit {
			typed = string(runes[:limit])
		}
		var clan string
		clan, c.number = clanNumber(typed)
		first, held, _ := strings.Cut(c.result.Name, ui.ClanSeparator)
		if clan != asciiLabel([]byte(held), selector) {
			if held, err = encodeSaveLabel(clan, selector); err != nil {
				return err
			}
		}
		c.result.Name, c.items = first, nil
		if held != "" {
			c.result.Name += ui.ClanSeparator + held
		}
		path := filepath.Join(store.path(row), character)
		was, err := os.Stat(path)
		if err != nil {
			return err
		}
		if _, _, err = f.writeCharacter(row, store, c, character); err == nil {
			// A time that cannot be set back costs the row its place alone.
			_ = os.Chtimes(path, time.Time{}, was.ModTime())
		}
		return err
	}
	if !f.directNewGame() {
		// The new entry runs the campaign's generator pages and stores the
		// result (MENU-169, R2-ENGINE-1840).
		out.New = func() *ui.ChargenEntry {
			return &ui.ChargenEntry{
				Model: ui.NewChargen(f.chargenSetup(generatorStartCharacter)),
				Begin: f.generatorBegin(generatorStartCharacter, generatorTarget{store: store}),
			}
		}
	}
	// Both games' list page has Delete (MENU-ROUTE-163; owner's picture of the
	// second game's original).
	out.CanDelete = func(name string) bool {
		_, err := characterFilePath(dir, name, row, fences, store.profile)
		return err == nil
	}
	out.PrepareDelete = func(name string) (func() error, error) {
		path, err := characterFilePath(dir, name, row, fences, store.profile)
		if err != nil {
			return nil, err
		}
		remove, err := prepareFileDelete(path, false, fences, osNamedSaveFiles{}, nil, store.profile.within(dir))
		if err != nil {
			return nil, err
		}
		return func() error {
			release, err := holdCharacter(path)
			if err != nil {
				return err
			}
			defer release()
			return remove()
		}, nil
	}
	return out
}
