package game

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"againrom/pkg/campaignset"
	"againrom/pkg/formats/alm"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// mapExts are the map file extensions, matched without regard to case: a stock
// install ships both `Kids.alm` and `Tomb.ALM`. An `.almx` file is an `.alm`
// that carries the extended script record (DIV-4603).
var mapExts = []string{".alm", extendedMapExt}

// extendedMapExt is the extension a map carrying the extended script record
// is named with.
const extendedMapExt = ".almx"

// IsMapPath recognizes map extensions accepted by the editor and the
// loose map listing.
func IsMapPath(name string) bool {
	return isMapExt(filepath.Ext(name), namefold.HostEqual)
}

// isMapExt reports whether ext names a map file under the equality same.
func isMapExt(ext string, same func(a, b string) bool) bool {
	for _, e := range mapExts {
		if same(ext, e) {
			return true
		}
	}
	return false
}

// scenarioIdentity is scenario.res's address identity and scenarioPrefix is
// that identity with its separator: the prefix of every map address this
// package resolves out of the campaign container.
//
// Both are DERIVED from the archive name this package already owns, through
// the one rule the filesystem itself applies to a host path — not spelt as
// a second literal beside ScenarioArchive. A second spelling is how a
// renamed container leaves the map list asking for an identity nothing in
// the set answers: every row would still list, off the enumeration, and
// every read of one would fail.
//
// ScenarioArchive is a constant whose stem is non-empty, so the derivation cannot
// fail here; the panic is what says so, in the MustCompile shape, and it can only
// fire if that constant is edited into something no address could ever name.
var (
	scenarioPrefix   = campaignset.Prefix
	scenarioIdentity = strings.TrimSuffix(scenarioPrefix, "/")
)

// NamedReader is one place maps come from: the names it holds, and the bytes
// behind a name.
//
// The map list is built from two of these rather than from a directory path and
// an archive, so the whole of the listing contract — the ordering, the metadata
// read, which rows are choosable — is decidable against in-memory stubs. The
// cases that matter most are the awkward ones: the same source text present in
// both sources, and two names differing only in case.
type NamedReader interface {
	Names() []string
	Read(name string) ([]byte, error)
}

// MapEntry is one row of the map list.
//
// Name is the map's own recorded name, which is EMPTY on most campaign maps —
// normal input, not a failure. Err is non-nil when the map's metadata would not
// decode; such a row is still listed, because dropping it would hide part of an
// install rather than report it.
type MapEntry struct {
	Source      string // the file name, or the entry name inside the archive
	FromArchive bool
	Name        string
	Err         error

	// Width, Height and Description are the map's own decoded size and
	// authored prose (alm.Info), zero/empty for a row Err marks unreadable.
	// They are the map-selection list's row-owned metadata
	// (TEXT-HOVERTEXT-052); DIV-1270 carries what this build shows of it.
	Width, Height int
	Description   string

	Word70, Word74 uint32

	// Mission is the campaign mission number this row starts, or ZERO for an
	// ordinary map row. A mission row is built OVER a map row by WithMissions
	// and carries that row's own Source, Name and Err unchanged — there is no
	// second read and no second rule for whether it can be chosen: Choosable()
	// below reads Err exactly as it always has, so a mission row is choosable
	// exactly when the map row it was made from is, by construction rather than
	// by a second arm here.
	Mission int

	// Title is the row's display title when its reader sets one: the map
	// editor's list sets the recorded name, else the mission title file.
	Title string

	// received is the map another player's game sent for this row, else nil.
	received *receivedMap
}

// Choosable reports whether the map can be picked.
func (e MapEntry) Choosable() bool { return e.Err == nil }

// Text renders the row: its source, the recorded name when there is one, and a
// mark when the metadata would not read. A row with a Title reads
// "Title (source)".
//
// It is ASCII because this screen's text is placeholder debug text drawn with
// the engine's built-in font; rendering the game's own fonts is a later story.
// The source comes first because it is the only thing every row has — a row
// leading with an empty recorded name would start with a blank.
//
// A MISSION ROW LEADS WITH ITS NUMBER. The number is the one fact about a
// mission row that is not already true of the map row it was built over, so
// it is what has to come first for the two to read apart by their text alone
// — everything after the leading branch is the ordinary rendering,
// unchanged, so a mission row still names the entry it starts from and still
// carries the unreadable mark when its map row does.
func (e MapEntry) Text() string {
	s := ""
	if e.Mission > 0 {
		s = fmt.Sprintf("Mission %d: ", e.Mission)
	}
	switch {
	case e.Title != "":
		s += e.Title + " (" + e.Source + ")"
	default:
		s += e.Source
		if e.Name != "" {
			s += " - " + e.Name
		}
	}
	if e.Err != nil {
		s += "  [unreadable]"
	}
	return s
}

// MapFeed streams map entries read off the caller's goroutine in discovery
// order. Entries closes when every source finishes or Stop is called.
type MapFeed struct {
	entries chan MapEntry
	stop    chan struct{}
	once    sync.Once
}

// Entries returns the channel of discovered map entries.
func (f *MapFeed) Entries() <-chan MapEntry { return f.entries }

// Stop halts discovery immediately without waiting for the current file read
// (DIV-7316).
func (f *MapFeed) Stop() {
	if f == nil {
		return
	}
	f.once.Do(func() { close(f.stop) })
}

func readMapEntry(src NamedReader, name string, fromArchive bool) MapEntry {
	data, err := src.Read(name)
	if err != nil {
		return MapEntry{Source: name, FromArchive: fromArchive, Err: err}
	}
	return decodeMapEntry(name, fromArchive, data)
}

func decodeMapEntry(name string, fromArchive bool, data []byte) MapEntry {
	e := MapEntry{Source: name, FromArchive: fromArchive}
	if info, err := alm.OpenInfo(data, alm.FormatOf(data)); err != nil {
		e.Err = err
	} else {
		e.Name = info.Name
		e.Width, e.Height, e.Description = info.Width, info.Height, info.ListDescription
		e.Word70, e.Word74 = info.Word70, info.Word74
	}
	return e
}

func feedStopped(stop <-chan struct{}) bool {
	select {
	case <-stop:
		return true
	default:
		return false
	}
}

func streamMapEntries(loose, archive NamedReader, stop <-chan struct{}, emit func(MapEntry) bool) bool {
	walk := func(src NamedReader, fromArchive bool) bool {
		if src == nil {
			return true
		}
		for _, name := range src.Names() {
			if feedStopped(stop) {
				return false
			}
			e := readMapEntry(src, name, fromArchive)
			if feedStopped(stop) || !emit(e) {
				return false
			}
		}
		return true
	}
	return walk(loose, false) && walk(archive, true)
}

// StartMapFeed starts a background reader over loose and archive in discovery
// order, delivering each decoded MapEntry on Entries.
func StartMapFeed(loose, archive NamedReader) *MapFeed {
	feed := &MapFeed{
		entries: make(chan MapEntry, 16),
		stop:    make(chan struct{}),
	}
	if loose == nil && archive == nil {
		close(feed.entries)
		return feed
	}
	go func() {
		defer close(feed.entries)
		streamMapEntries(loose, archive, feed.stop, func(e MapEntry) bool {
			select {
			case feed.entries <- e:
				return true
			case <-feed.stop:
				return false
			}
		})
	}()
	return feed
}

// BuildMapList assembles the one map list from a loose-file source and an
// archive source by draining StartMapFeed to its end and sorting the result.
func BuildMapList(loose, archive NamedReader) []MapEntry {
	feed := StartMapFeed(loose, archive)
	defer feed.Stop()
	var out []MapEntry
	for e := range feed.Entries() {
		out = append(out, e)
	}

	// SliceStable, so even two rows equal on all three keys keep the order they
	// were appended in and the list is reproducible run to run.
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.FromArchive != b.FromArchive {
			return !a.FromArchive // loose first
		}
		if fa, fb := namefold.Host(a.Source), namefold.Host(b.Source); fa != fb {
			return fa < fb
		}
		return a.Source < b.Source
	})
	return out
}

// WithMissions returns the mission rows built from list's own campaign
// entries, followed by list UNCHANGED.
//
// BuildMapList answers one question — what maps does this install hold — and
// this asks a second one OVER its result rather than folding into it: which
// of those maps also open as a mission, and in what order. Composing the two
// at the call site is what keeps BuildMapList's own ordering rule, and every
// assertion already written against it, untouched: WithMissions never
// rewrites list, only reads it and prepends what it derives, so every row
// that was listed before is still listed, in its own order, with its own
// text.
//
// A row YIELDS a mission row exactly when it is FromArchive and its stem —
// the source with its path and extension removed — parses as a positive
// decimal integer: the campaign container's own rule, and MissionMap's own
// inverse (strconv.Itoa there, strconv.Atoi here), so no mission number, map
// name or campaign extent is ever spelled as a constant here. Add a map to
// the container and its row appears; rename one and its row moves; a loose
// file mints no mission row no matter what its name reads as, because it is
// not a campaign entry regardless.
//
// Ordering is ascending by the parsed number, sort.SliceStable so two rows
// that (in a modded install) claimed the same number keep the order the
// underlying list already put them in. Ordering by text instead would put
// mission 100 before mission 20.
func WithMissions(list []MapEntry) []MapEntry {
	missions := make([]MapEntry, 0, len(list))
	for _, e := range list {
		n, ok := missionNumber(e)
		if !ok {
			continue
		}
		missions = append(missions, MapEntry{
			Source:      e.Source,
			Name:        e.Name,
			Err:         e.Err,
			Mission:     n,
			Width:       e.Width,
			Height:      e.Height,
			Description: e.Description,
			Word70:      e.Word70,
			Word74:      e.Word74,
		})
	}
	sort.SliceStable(missions, func(i, j int) bool {
		return missions[i].Mission < missions[j].Mission
	})

	out := make([]MapEntry, 0, len(missions)+len(list))
	out = append(out, missions...)
	out = append(out, list...)
	return out
}

// missionNumber answers the mission number a map row's own name yields, and
// whether it yields one at all.
//
// Only a FromArchive row is asked at all: a loose file is never a campaign
// entry, whatever its name reads as. The stem asked about is the source's
// file-name component with its extension removed — exactly what MissionMap
// composes back into an address with strconv.Itoa, so the two are inverses
// of one another and neither can drift from the other's idea of what a
// mission number looks like. A stem that does not parse, or parses to zero
// or a negative number, answers no row: campaign maps are numbered from one,
// and a modded container's stray `bonus.alm` is silence here rather than a
// row nothing could ever open.
func missionNumber(e MapEntry) (int, bool) {
	if !e.FromArchive {
		return 0, false
	}
	base := e.Source
	if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
		base = base[i+1:]
	}
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	n, err := strconv.Atoi(stem)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// dirMaps lists the loose maps in one directory and reads them through the loose
// filesystem over it.
type dirMaps struct {
	loose *vfs.FS
	names []string
}

// DirMaps lists the map files directly inside root, and reads them through loose,
// the read-only filesystem over that same root.
//
// The LISTING IS STILL A SCAN, and legitimately so: the filesystem never
// enumerates its directory tier, so nothing else can say which loose files
// an install ships. The scan is NOT recursive: it covers the asset root
// itself and not its subdirectories, so an install's `Allods` or `Help`
// folder cannot contribute rows. A name is kept when its extension
// case-folds to `.alm`, which is what lets `Kids.alm` and `Tomb.ALM` both
// list while a near-miss like `KIDS.LM` does not.
//
// The READ is the flip: a row's bytes come from its own bare file name
// resolved as an address on the loose filesystem — a separator-less
// address, which names no container identity and so reaches the loose tier
// exactly as every address does. This package holds no second code path onto
// the host beside it.
//
// An address is FOLDED before it is looked up, so the row a scan listed as
// `Tomb.ALM` is read as `tomb.alm`, and the loose tier matches that against
// the root's own listing with case folded: the file resolves on a
// case-sensitive host as on Windows.
func openDirEntries(root string) ([]os.DirEntry, error) {
	f, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1)
}

func DirMaps(root string, loose *vfs.FS) (NamedReader, error) {
	ents, err := openDirEntries(root)
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", root, err)
	}
	d := &dirMaps{loose: loose}
	for _, ent := range ents {
		if ent.IsDir() {
			continue
		}
		if !IsMapPath(ent.Name()) {
			continue
		}
		d.names = append(d.names, ent.Name())
	}
	return d, nil
}

func (d *dirMaps) Names() []string { return d.names }

func (d *dirMaps) Read(name string) ([]byte, error) {
	return readMapSource(nil, d.loose, ui.MapSource{Kind: ui.SourceLoose, Path: name})
}

// readMapSource is the one read of a map by its source, for the lists and the
// editor: a scenario map from the containers, a loose map from the loose
// filesystem, a host file from the host. A new map has no bytes to read.
func readMapSource(containers, loose *vfs.FS, src ui.MapSource) ([]byte, error) {
	fsys, address, missing := loose, src.Path, "no loose filesystem"
	switch src.Kind {
	case ui.SourceHost:
		return os.ReadFile(src.Path)
	case ui.SourceScenario:
		fsys, address, missing = containers, scenarioPrefix+src.Path, "no container filesystem"
	}
	if fsys == nil {
		return nil, fmt.Errorf("%s", missing)
	}
	return fsys.ReadFile(address)
}

// archiveMaps lists the maps the campaign container holds, over the container
// filesystem the whole set is addressed through.
type archiveMaps struct {
	containers *vfs.FS
	names      []string
}

// ArchiveMaps lists the map entries scenario.res holds, over containers.
//
// The listing is the filesystem's own ENUMERATION filtered to the scenario
// identity, not a scan of one archive handle. The identity is what selects
// the container — equality on the address's leading segment, so a `.alm`
// entry in another listed container is not a campaign map and is not listed
// — and this package names scenario.res once, in that identity, holding no
// reader of its own on the file.
//
// A row's source text is the address's REMAINDER: the entry path inside the
// container, which is exactly the path the archive reader reported before the
// flip, so every displayed row, every ordering key and the picker's whole
// appearance are unchanged.
//
// The scan is flat: an archive stored as an entry inside another archive is one
// opaque blob and is not descended into. On the shipped scenario.res that is
// exactly right — its 28 maps sit at the root beside three registry files, and
// those 31 records are the whole container: it nests no archive at all.
func ArchiveMaps(containers *vfs.FS) NamedReader {
	m := &archiveMaps{containers: containers}
	if containers == nil {
		return m
	}
	for _, e := range containers.Entries() {
		if e.Source.Identity != scenarioIdentity {
			continue
		}
		name := strings.TrimPrefix(e.Address, scenarioPrefix)
		if !isMapExt(filepath.Ext(name), namefold.ArchiveEqual) {
			continue
		}
		m.names = append(m.names, name)
	}
	return m
}

func (m *archiveMaps) Names() []string { return m.names }

func (m *archiveMaps) Read(name string) ([]byte, error) {
	return readMapSource(m.containers, nil, ui.MapSource{Kind: ui.SourceScenario, Path: name})
}

// MultiplayerMapRule is one game's multiplayer map choice rule: ShowLevel shows +0x88
// (R2-ENGINE-1842), and LevelMin..LevelMax clamps the choice level bounds.
// Extras gives the page Size and Level columns, Chat, Players and the host
// icon.
type MultiplayerMapRule struct {
	ShowLevel          bool
	Extras             bool
	LevelMin, LevelMax int32
}

// mapLevel is the level word of a map of the rule's game, which the entry
// refuses by: none, 0, for a game whose maps carry no level word.
func (r MultiplayerMapRule) mapLevel(word uint32) uint32 {
	if r.LevelMax == 0 {
		return 0
	}
	return word
}

// choiceLevel is the level the choice refuses by: the map's level word
// within LevelMin..LevelMax, and none for a map without a level.
func (r MultiplayerMapRule) choiceLevel(level uint32) uint32 {
	if r.mapLevel(level) == 0 {
		return 0
	}
	return uint32(min(max(int32(level), r.LevelMin), r.LevelMax))
}

func admitsMultiplayerMap(e MapEntry) (ok, failed bool) {
	if e.FromArchive || e.Mission > 0 {
		return false, false
	}
	if e.Err != nil {
		return false, true
	}
	// Either game's choice lists the maps for several players alone
	// (SESS-100, R2-ENGINE-2635).
	return alm.SessionMode(e.Word70), false
}

// MultiplayerMaps filters list to loose maps admitted by rule, omitting
// entries that failed to decode and returning how many failed.
func MultiplayerMaps(list []MapEntry, rule MultiplayerMapRule) (kept []MapEntry, failed int) {
	for _, e := range list {
		ok, bad := admitsMultiplayerMap(e)
		if bad {
			failed++
			continue
		}
		if ok {
			kept = append(kept, e)
		}
	}
	return kept, failed
}

// MultiplayerMapsFromDir lists the multiplayer maps directly inside root
// through DirMaps and BuildMapList, leaving out maps that fail to decode and
// returning how many failed. Nothing is written.
func MultiplayerMapsFromDir(root string, rule MultiplayerMapRule) (kept []MapEntry, failed int, err error) {
	loose, err := vfs.Open(nil, []string{root})
	if err != nil {
		return nil, 0, err
	}
	dir, err := DirMaps(root, loose)
	if err != nil {
		return nil, 0, err
	}
	kept, failed = MultiplayerMaps(BuildMapList(dir, nil), rule)
	return kept, failed, nil
}

func mapPickerRow(e MapEntry, selector int, levelFmt string, titleOnly bool) ui.PickerRow {
	text := e.Text()
	if titleOnly {
		text = e.Source
		if e.Name != "" {
			text = e.Name
		}
		if e.Err != nil {
			text += "  [unreadable]"
		}
	}
	if levelFmt != "" {
		text += "  " + fmt.Sprintf(levelFmt, e.Word74)
	}
	return ui.PickerRow{
		Text:        text,
		Choosable:   e.Choosable(),
		Width:       e.Width,
		Height:      e.Height,
		Description: EncodeInstallText(e.Description, selector),
		Word70:      e.Word70,
		Word74:      e.Word74,
	}
}

// MapPickerRows builds ui.PickerRow values from entries. When levelFmt is
// non-empty, each row appends the formatted Word74 level (R2-ENGINE-1842).
// titleOnly leads each row with the map's recorded title alone, keeping the
// file name when the title is empty.
func MapPickerRows(entries []MapEntry, selector int, levelFmt string, titleOnly bool) []ui.PickerRow {
	rows := make([]ui.PickerRow, len(entries))
	for i, e := range entries {
		rows[i] = mapPickerRow(e, selector, levelFmt, titleOnly)
	}
	return rows
}

// mapListSizeBorder is the 16-tile border subtracted from map header width and
// height for the multiplayer map list's Size column (MENU-067, TEXT-083).
const mapListSizeBorder = 16

func mapSizeText(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	if w > mapListSizeBorder && h > mapListSizeBorder {
		w -= mapListSizeBorder
		h -= mapListSizeBorder
	}
	return fmt.Sprintf("%dx%d", w, h)
}

// mapLevelText is a map's level in words, by its last decimal digit: 0 and 1
// are the first word, 4 and above the last (R2-ENGINE-5859).
func mapLevelText(level uint32, levelWords [4]string, levelFmt string) string {
	if word := levelWords[max(min(level%10, 4), 1)-1]; word != "" {
		return word
	}
	if levelFmt != "" {
		return fmt.Sprintf(levelFmt, level)
	}
	return ""
}

func multiplayerMapItem(e MapEntry, selector int, rule MultiplayerMapRule, levelWords [4]string, levelFmt string, bounds levelBounds) ui.MapChoiceItem {
	fmtStr := ""
	if rule.ShowLevel && !rule.Extras {
		fmtStr = levelFmt
	}
	row := mapPickerRow(e, selector, fmtStr, rule.Extras)
	if e.received != nil && e.received.mark != "" {
		row.Text += " " + e.received.mark
	}
	if rule.Extras {
		level := ""
		if rule.ShowLevel {
			level = mapLevelText(e.Word74, levelWords, levelFmt)
		}
		row.Text = row.Text + "\t" + mapSizeText(e.Width, e.Height) + "\t" + level
	}
	row.Choosable = row.Choosable && bounds.refusal(rule.choiceLevel(e.Word74)) == 0
	return ui.MapChoiceItem{Source: e.Source, Row: row}
}

// MultiplayerMapItems pairs each entry with its row from MapPickerRows; a rule
// with Extras makes the row three tab-separated columns (title, size, level);
// a row whose level bounds refuse is not choosable.
func MultiplayerMapItems(entries []MapEntry, selector int, rule MultiplayerMapRule, levelWords [4]string, levelFmt string, bounds levelBounds) []ui.MapChoiceItem {
	items := make([]ui.MapChoiceItem, len(entries))
	for i, e := range entries {
		items[i] = multiplayerMapItem(e, selector, rule, levelWords, levelFmt, bounds)
	}
	return items
}

// StartMultiplayerMapFeed streams multiplayer map choice rows from loose (and
// keptDir when non-empty) in discovery order on a background goroutine, opening
// with the first admitted map found.
func StartMultiplayerMapFeed(loose NamedReader, keptDir, keptMark string, selector int, rule MultiplayerMapRule, levelWords [4]string, levelFmt string, bounds levelBounds) ui.MapChoiceFeed {
	if loose == nil && keptDir == "" {
		return ui.MapChoiceFeed{}
	}
	items := make(chan ui.MapChoiceItem, 16)
	stop := make(chan struct{})
	var once sync.Once
	stopFn := func() { once.Do(func() { close(stop) }) }
	go func() {
		defer close(items)
		seen := map[string]struct{}{}
		send := func(e MapEntry) bool {
			if ok, _ := admitsMultiplayerMap(e); !ok {
				return true
			}
			item := multiplayerMapItem(e, selector, rule, levelWords, levelFmt, bounds)
			select {
			case items <- item:
				return true
			case <-stop:
				return false
			}
		}
		if !streamMapEntries(loose, nil, stop, func(e MapEntry) bool {
			seen[namefold.Host(e.Source)] = struct{}{}
			return send(e)
		}) {
			return
		}
		if keptDir == "" || feedStopped(stop) {
			return
		}
		entries, err := openDirEntries(keptDir)
		if err != nil {
			return
		}
		for _, file := range entries {
			if feedStopped(stop) {
				return
			}
			if _, dup := seen[namefold.Host(file.Name())]; dup {
				continue
			}
			e, ok := readKeptMapEntry(keptDir, file.Name(), keptMark)
			if !ok {
				continue
			}
			if feedStopped(stop) || !send(e) {
				return
			}
		}
	}()
	first, ok := <-items
	if !ok {
		stopFn()
		return ui.MapChoiceFeed{}
	}
	return ui.MapChoiceFeed{
		First: []ui.MapChoiceItem{first},
		Items: items,
		Stop:  stopFn,
	}
}
