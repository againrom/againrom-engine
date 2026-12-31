package game

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/herokind"
	"againrom/pkg/launch"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/namefold"
)

// testPlayCopy is the one builder of the copy of the open mod a test play
// starts, for every game and for a map no row names. The author's rows stand
// in the copy as they are, on the lines they have in the author's file; the
// row test play makes for a chosen party, or for a map with no row to play,
// stands after them. What the game's load refuses of the author's own set is
// left out as a comment, one warning each, until the copy loads.
type testPlayCopy struct {
	s     *mapInspectionEdits
	ws    *editorWorkspaceState
	party []mod.GuestMember
	hero  herokind.Kind

	data  []byte // the open map
	files map[string][]byte
	text  []byte        // the author's missions file, less what is left out
	rows  []mod.Mission // the author's missions the copy holds
	own   *mod.Mission  // the open map's mission, nil for a map no row names

	made  bool  // the map plays under a made row
	plain bool  // the made row takes the map, the texts and the party alone
	lost  error // what left the open map's own mission out

	start launch.ModStart // what the game starts the copy with

	checks *modMapChecks
	warned []string
	// gone names the missions left out by number and key; unlinked are the
	// missions a link left out led to. A refusal that follows from either is
	// no problem of the author's.
	gone     []string
	unlinked map[int]bool
}

// newTestPlayCopy reads the open project as a save of map b writes it.
func (s *mapInspectionEdits) newTestPlayCopy(b []byte, party []mod.GuestMember, hero herokind.Kind) (*testPlayCopy, error) {
	if err := s.unchangedModSource(); err != nil {
		return nil, err
	}
	if s.unplacedMap() {
		return nil, wordErr("editor.mod.err.addmap")
	}
	// A cleared number is said before the project is written with it.
	if d := s.workspace.Project; d.Selected >= 0 {
		m, err := d.selected(s.workspace.Package, s.inspector.word)
		if err == nil && !m.Off && m.Number <= 0 {
			return nil, wordErr("editor.err.tp.nonumber")
		}
	}
	files, missions, current, _, err := s.retainedPackageFiles(b)
	if err != nil {
		return nil, err
	}
	c := &testPlayCopy{s: s, ws: s.workspace, party: party, hero: hero, data: b, files: files, text: files[mod.MissionsFile],
		rows: slices.Clone(missions), checks: &modMapChecks{}, unlinked: map[int]bool{}}
	if s.looseMap() {
		c.made = true
	} else {
		c.own, c.made = &current, party != nil && c.ws.Project.Selected >= 0
	}
	return c, nil
}

// write publishes the first copy the game's load admits and answers its
// mission and its mods folder. The stage of writeTestMod reads each copy as
// the game's launch does; a refusal of the test map itself, or one that names
// nothing the copy can do without, is the answer.
func (c *testPlayCopy) write(profile RuntimeProfile, player launch.StarterMods, known bool) (_ mod.Mission, _ string, said error) {
	defer func() { said = c.naming(said) }()
	x := c.s.inspector
	for {
		m, expected, err := c.settled()
		if err != nil {
			return m, "", err
		}
		plan := &missionPackagePlan{ID: c.ws.Package.ID, Record: editorPackageRecord, Files: c.files, Word: x.word, Check: func(r modrt.Result) error {
			if err := x.admitPackage(r, c.checks); err != nil {
				return err
			}
			return checkMissionProjection(x.word, expected, r.Missions, c.ws.Package.ID)
		}, Start: func(project mod.Entry, base string) ([]mod.Entry, []mod.SettingFlag, error) {
			start, loads, err := x.testPlayStart(project, base, player, known)
			c.start = start
			return loads, start.Settings, err
		}}
		if x.mod != nil {
			plan.Source = x.mod.dir
		}
		dir, err := writeTestMod(profile, x.archives.Root, m, plan, c.s.packageProtected()...)
		var refused packageRefusal
		if err == nil || !errors.As(err, &refused) {
			return m, dir, err
		}
		if !c.leaveOut(refused.error) {
			// The made row stands on no line of the author's file; what left
			// the map's own row out does.
			if c.made && c.lost != nil {
				err = c.lost
			}
			return m, "", err
		}
	}
}

// settled composes the copy once the route checks refuse nothing more of the
// author's missions that can be left out. It writes nothing.
func (c *testPlayCopy) settled() (mod.Mission, []mod.Mission, error) {
	for {
		if err := c.problem(); err != nil && c.leaveOut(err) {
			continue
		}
		return c.compose()
	}
}

// madeLine is the first line of the copy's missions file past the author's.
func (c *testPlayCopy) madeLine() int {
	n := bytes.Count(c.text, []byte("\n")) + 1
	if len(c.text) != 0 && !bytes.HasSuffix(c.text, []byte("\n")) {
		n++
	}
	return n
}

// compose writes the copy's missions file and answers the mission the game
// starts and the rows the file holds.
func (c *testPlayCopy) compose() (mod.Mission, []mod.Mission, error) {
	if c.text != nil {
		c.files[mod.MissionsFile] = c.text
	}
	if !c.made {
		return *c.own, c.rows, nil
	}
	row, err := c.s.testPlayRow(c.ws, c.rows, c.own, c.party, c.hero)
	kept, text := c.rows, c.text
	if placed := err == nil && c.placed(&row); !placed && c.own != nil {
		// No mission stands free for a row beside the author's: the copy's own
		// row of the map takes the party and keeps its number and key.
		row, err = c.partyRow(), nil
		if i := c.rowOf(c.own.Number); i >= 0 {
			if at := c.lines(); at[c.own.Number] > 0 {
				text, _, _ = mod.LeaveOut(text, at[c.own.Number])
			}
			kept = slices.Delete(slices.Clone(kept), i, i+1)
		}
	}
	if err != nil {
		return mod.Mission{}, nil, err
	}
	if c.plain {
		row.Report, row.ReportPlace, row.Adjust, row.Gold = "", "", nil, 0
	}
	if row.Map == "" {
		row.Map = c.s.place().Free(c.s.projectFiles(c.ws.Project)).Map
		c.files[row.Map] = bytes.Clone(c.data)
	}
	next := slices.Clone(kept)
	// The made row names the map file that was a declaration by its name; a
	// row says the same of the mission it replaces.
	if c.own != nil && c.lines()[c.own.Number] == 0 && row.Number != c.own.Number && c.rowOf(c.own.Number) >= 0 {
		next = append(next, c.own.AsRow(c.freeKey("map"+strconv.Itoa(c.own.Number))))
	}
	next = append(next, row)
	c.files[mod.MissionsFile], err = writeHeld(mod.MissionsFile, text, mod.Data{Missions: mod.MissionData{Missions: next}, Before: mod.DataBefore{Missions: kept}})
	return row, next, err
}

// partyRow is the open map's own mission with the chosen party.
func (c *testPlayCopy) partyRow() mod.Mission {
	key := c.own.Key
	if key == "" {
		key = c.freeKey("testplay")
	}
	row := c.own.AsRow(key)
	if c.party != nil {
		row.Party, row.MainParty, row.Guest, row.Chapter, row.Carry = c.party, false, 0, 0, ""
		row.Class, row.Sex = "", ""
	}
	return row
}

func (c *testPlayCopy) freeKey(stem string) string {
	return freeMissionKey(c.ws.Project.Missions, stem)
}

func freeMissionKey(rows []mod.Mission, stem string) string {
	return mod.RecordKey(stem, func(key string) bool {
		return slices.ContainsFunc(rows, func(m mod.Mission) bool { return m.Key == key })
	})
}

// placed gives the made row the mission it plays after: the one it has, else
// the first main mission of the mod's campaign whose win opens a town and
// that no other mission of the copy follows. It reports false when the
// campaign has none.
func (c *testPlayCopy) placed(row *mod.Mission) bool {
	if row.Campaign() {
		return true
	}
	x := c.s.inspector
	camp, err := c.campaign()
	if err != nil {
		return false
	}
	d := c.beside(mod.MissionData{Missions: append(slices.Clone(c.rows), *row)})
	last := &d.Missions[len(d.Missions)-1]
	for _, after := range append([]int{row.After}, camp.Main...) {
		last.After = after
		if _, _, err := mod.MergeMissions(d); err == nil && checkGuest(camp, x.archives.Containers, d, *last) == nil {
			row.After = after
			return true
		}
	}
	return false
}

// spine is the campaign the copy's missions stand in before they apply;
// joined reports that they already have: a campaign the mod itself brings is
// read from its admitted context.
func (c *testPlayCopy) spine() (camp Campaign, joined bool, err error) {
	x := c.s.inspector
	if m := x.mod; m != nil && m.loaded != nil && m.flow != nil && slices.ContainsFunc(m.loaded.Files.Files, func(f mod.InstallFile) bool {
		return mod.FoldAddress(f.Address) == mod.FoldAddress(ScenarioRegistry)
	}) {
		return m.flow.campaign, true, nil
	}
	if camp, err = x.installCampaign(); err != nil {
		return camp, false, err
	}
	return heldCampaign(x.archives, camp), false, nil
}

// campaign is the spine with the copy's missions, or the spine alone while
// the game refuses them.
func (c *testPlayCopy) campaign() (Campaign, error) {
	camp, joined, err := c.spine()
	if err != nil || joined {
		return camp, err
	}
	d := c.joined(mod.MissionData{Missions: c.rows})
	d.HandedOut = c.handedOut()
	if with, err := camp.withModMissions(d); err == nil {
		return with, nil
	}
	return camp, nil
}

// joined is beside with the missions the map files of the required mods name.
func (c *testPlayCopy) joined(d mod.MissionData) mod.MissionData {
	d = c.beside(d)
	if listed, _, err := d.Listed(c.s.inspector.missionAnswer()); err == nil {
		return listed
	}
	return d
}

// beside is the copy's missions d in the set they load in: after those of the
// mods the project requires.
func (c *testPlayCopy) beside(d mod.MissionData) mod.MissionData {
	m := c.s.inspector.mod
	if m == nil || m.loaded == nil || len(m.loaded.Ordered) < 2 {
		return d
	}
	all := m.loaded.Missions.WithProjectRows(c.ws.Package.ID, d.Missions, c.ws.Project.Points)
	all.Requires = mod.RequiresOf(m.loaded.Ordered)
	return all
}

// required is the mod the refusal err stands on when it is not the project:
// one the project requires, else empty. The copy holds none of its files, so
// nothing of it can be left out.
func (c *testPlayCopy) required(err error) string {
	id, opened := mod.RefusedMod(err), c.s.inspector.mod
	if id == c.ws.Package.ID || opened != nil && id == opened.id {
		return ""
	}
	return id
}

// naming is err with the name of the required mod it stands on: a file of that
// mod may have the name of a file of the author.
func (c *testPlayCopy) naming(err error) error {
	id := c.required(err)
	if id == "" || worded(err) {
		return err
	}
	x := c.s.inspector
	if file := x.modFileRefusal(err); file != nil {
		return wordCause(err, "editor.mod.wrap.mod", id, file.Error())
	}
	own := err
	var in *mod.ModError
	if errors.As(err, &in) {
		own = in.Err
	}
	return wordCause(err, "editor.mod.wrap.mod", id, x.contextError(own))
}

// handedOut are the missions the mod's towns hand out, as opened and as
// drafted.
func (c *testPlayCopy) handedOut() []int {
	out := mod.TownData{Offers: c.ws.Project.Towns}.HandedOut()
	if m := c.s.inspector.mod; m != nil && m.loaded != nil {
		out = append(out, m.loaded.Towns.HandedOut()...)
	}
	return out
}

// problem is the first refusal the game's route checks give the author's
// missions. It names what the staged load would, before a copy is staged.
func (c *testPlayCopy) problem() error {
	camp, joined, err := c.spine()
	if err != nil || joined {
		return nil
	}
	d, err := c.parsed()
	if err != nil {
		return nil
	}
	if x := c.s.inspector; x.mod != nil {
		if d, err = x.modMissions(x.mod.description(), d.Missions); err != nil {
			return err
		}
	}
	d = c.joined(d)
	d.HandedOut = c.handedOut()
	if d, _, err = mod.MergeMissions(d); err == nil {
		_, err = camp.withModMissions(d)
	}
	return err
}

// parsed is the author's rows with their lines.
func (c *testPlayCopy) parsed() (mod.MissionData, error) {
	return mod.ParseMissions(c.ws.Package.ID, mod.MissionsFile, c.text, func(key string) (string, bool) { return key, true }, c.s.inspector.pageLanguage())
}

func (c *testPlayCopy) lines() map[int]int {
	out := map[int]int{}
	if d, err := c.parsed(); err == nil {
		for _, m := range d.Missions {
			out[m.Number] = m.Line
		}
	}
	return out
}

func (c *testPlayCopy) rowOf(number int) int {
	return slices.IndexFunc(c.rows, func(m mod.Mission) bool { return m.Number == number })
}

// refusedAt is the file and the line a refusal of the game's load names.
func refusedAt(err error) (file string, line int) {
	var layer *mod.LayerError
	var row *modItemFileError
	var item *mod.ItemFileError
	switch {
	case errors.As(err, &layer):
		return layer.File, layer.Line
	case errors.As(err, &row):
		return row.file, row.line
	case errors.As(err, &item):
		return item.File, item.Line
	}
	return "", 0
}

// leaveOut takes what err names out of the copy and reports whether the
// changed copy is worth another load.
func (c *testPlayCopy) leaveOut(err error) bool {
	if c.required(err) != "" {
		return false
	}
	file, line := refusedAt(err)
	if file == mod.MissionsFile && line > 0 {
		if c.made && line >= c.madeLine() {
			again := !c.plain
			c.plain = true
			return again
		}
		return c.leaveRow(line, err)
	}
	if ext := path.Ext(file); line == 0 && (ext == ".alm" || ext == extendedMapExt) {
		return c.leaveMap(file, err)
	}
	if line == 0 || !strings.HasPrefix(file, "data/") {
		return false
	}
	name, src, _ := c.draftOf(file)
	if src == nil && c.s.inspector.mod != nil {
		src, _, _ = mod.ReadInside(c.s.inspector.mod.dir, file)
	}
	out, left, ok := mod.LeaveOut(src, line)
	if !ok || left == "" {
		return false
	}
	c.files[name] = out
	// The rows were checked against the file as it was.
	c.checks = &modMapChecks{}
	if !slices.ContainsFunc(c.gone, func(name string) bool { return namesMission(left, name) }) {
		c.warn(err, line)
	}
	return true
}

// draftOf is the copy's draft of file, matched as the mod tree matches names,
// and the name it is written under.
func (c *testPlayCopy) draftOf(file string) (name string, data []byte, ok bool) {
	v := projectView(nil, c.files)
	data, ok = v.Draft(file)
	return cmp.Or(v.folded[namefold.ModTree(file)], file), data, ok
}

// leaveMap leaves out the map file whose name declares a mission; the open
// map stays and plays under a made row.
func (c *testPlayCopy) leaveMap(file string, err error) bool {
	if c.own != nil && c.own.Map == file || c.ws.Project.Loose == file {
		if c.made {
			return false
		}
		c.made, c.lost = true, err
	} else if name, data, drafted := c.draftOf(file); drafted && data == nil {
		return false
	} else {
		c.files[name] = nil
	}
	at := c.lines()
	if i := slices.IndexFunc(c.rows, func(m mod.Mission) bool { return at[m.Number] == 0 && m.Map == file }); i >= 0 {
		c.gone = append(c.gone, strconv.Itoa(c.rows[i].Number))
		c.rows = slices.Delete(c.rows, i, i+1)
	}
	c.warn(err, 0)
	return true
}

func namesMission(text, name string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).MatchString(text)
}

// leaveRow leaves out the link at line, or the author's row that holds it.
func (c *testPlayCopy) leaveRow(line int, err error) bool {
	d, bad := c.parsed()
	if bad != nil {
		return false
	}
	at, starts := -1, 0
	for i, m := range d.Missions {
		if m.Line <= line {
			at, starts = i, m.Line
		}
	}
	if slices.ContainsFunc(d.Points, func(p mod.MissionPoint) bool { return p.Line <= line && p.Line > starts }) {
		text, _, ok := mod.LeaveOut(c.text, line)
		if ok {
			c.text = text
			c.warn(err, line)
		}
		return ok
	}
	if at < 0 {
		return false
	}
	row := d.Missions[at]
	i := c.rowOf(row.Number)
	text, _, ok := mod.LeaveOut(c.text, line, "AutoGetMission")
	if i < 0 || !ok {
		return false
	}
	c.text = text
	follows := false
	links := row.AutoLinks()
	if row.SetsLink() && row.AutoLine == line {
		for _, l := range links {
			follows = follows || slices.Contains(c.gone, strconv.Itoa(l.Mission))
		}
		c.rows[i].AutoGetMission, c.rows[i].Links, c.rows[i].AutoLine = nil, nil, 0
		if c.own != nil && c.own.Number == row.Number {
			c.own.AutoGetMission, c.own.Links, c.own.AutoLine = nil, nil, 0
		}
	} else {
		follows = c.unlinked[row.Number]
		c.gone = append(c.gone, strconv.Itoa(row.Number))
		if row.Key != "" {
			c.gone = append(c.gone, row.Key)
		}
		c.rows = slices.Delete(c.rows, i, i+1)
		if c.own != nil && c.own.Number == row.Number {
			c.made, c.lost = true, err
		}
	}
	for _, l := range links {
		c.unlinked[l.Mission] = true
	}
	if !follows {
		c.warn(err, line)
	}
	return true
}

// warn keeps err for the started line, in the window's words and with the
// author's line.
func (c *testPlayCopy) warn(err error, line int) {
	said := c.s.inspector.contextError(err)
	if file, _ := refusedAt(err); line > 0 && !strings.Contains(said, strconv.Itoa(line)) {
		said = fmt.Sprintf("%s:%d: %s", file, line, said)
	}
	if !slices.Contains(c.warned, said) {
		c.warned = append(c.warned, said)
	}
}
