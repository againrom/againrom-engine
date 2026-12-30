package game

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"path/filepath"
	"slices"

	"againrom/pkg/namefold"
)

const (
	// netMapPart is the most bytes of a map file one packet carries.
	netMapPart = 1 << 15
	// netMapLimit is the longest map file a joined player takes.
	netMapLimit = 1 << 24
)

// NetMapFile is one step of the host's map reaching the joined player
// (R2-ENGINE-5995): he asks for the file from Offset on, the host answers with
// Data of Total bytes, and Held tells the host that he has the file. Choice is
// the start's that named the map.
type NetMapFile struct {
	Name          string
	Sum           uint32
	Choice        uint32 `json:",omitempty"`
	Held          bool   `json:",omitempty"`
	Map           int    `json:",omitempty"` // how much of Total is the map, its dialogues after it
	Offset, Total int    `json:",omitempty"`
	Data          []byte `json:",omitempty"`
}

// mapFetch is the map the joined player is being sent.
type mapFetch struct {
	name   string
	sum    uint32
	choice uint32
	total  int
	size   int // NetMapFile.Map
	data   []byte
}

// mapFileSum covers the transmitted bytes in order.
func mapFileSum(b []byte) uint32 {
	return crc32.ChecksumIEEE(b)
}

// receivedMap keeps the chosen map in memory or in a profile file
// (DIV-7208). A local file reads dialogues through the loose filesystem.
// The install is never written.
type receivedMap struct {
	files      netMapFiles
	local      entrySource
	path, mark string
	sum        uint32
}

func (m *receivedMap) Read(string) ([]byte, error) {
	if m.path != "" {
		files, err := readKeptMap(m.path, m.sum)
		return files.data, err
	}
	return bytes.Clone(m.files.data), nil
}

// entry lists the selected map under its file name.
func (m *receivedMap) entry(name string, data []byte) MapEntry {
	e := decodeMapEntry(name, false, data)
	e.received = m
	return e
}

// addedMap reports that source may name a map put into the maps folder after
// f.Maps was built. Only a list fed from the install's folder holds such a row
// (multiplayerMapFeed); without a folder f.Maps is the whole list.
func (in *InstallResources) addedMap(source string) bool {
	a := in.Archives
	return a != nil && a.Root != "" && a.Loose != nil && namefold.Component(source) && IsMapPath(source)
}

func (in *InstallResources) listedLooseMap(source string) MapEntry {
	i := slices.IndexFunc(in.Maps, func(e MapEntry) bool { return !e.FromArchive && e.Mission == 0 && e.Source == source })
	if i < 0 {
		return MapEntry{}
	}
	return in.Maps[i]
}

// looseMap is the file of the loose map source names.
func (in *InstallResources) looseMap(source string) ([]byte, *receivedMap, error) {
	e := in.listedLooseMap(source)
	if in.addedMap(source) {
		b, err := in.Archives.Loose.ReadFile(source)
		if !errors.Is(err, fs.ErrNotExist) || e.received == nil {
			return b, nil, err
		}
	}
	if e.Source == "" {
		return nil, nil, fmt.Errorf("%s %w", source, errNoSessionMap)
	}
	b, err := in.mapBytes(e)
	return b, e.received, err
}

// receivedEntry is the list row of a received map under name.
func receivedEntry(name string, files netMapFiles, sum uint32) (MapEntry, error) {
	if !namefold.Component(name) {
		return MapEntry{}, fmt.Errorf("%q names no map file", name)
	}
	m := &receivedMap{files: files, sum: sum}
	e := m.entry(name, files.data)
	return e, e.Err
}

// setMap makes source the host's map with the sum of its files.
func (g *netGame) setMap(source string) bool {
	var sent sentMap
	if files, err := g.f.looseFiles(source); err == nil {
		whole := files.whole()
		sent = sentMap{source: source, sum: mapFileSum(whole), whole: whole, size: len(files.data)}
		if m, err := g.f.files().openMap(files.data); err == nil {
			for _, group := range m.Groups {
				sent.computers = append(sent.computers, asciiLabel([]byte(group.Name), g.f.textSelector()))
			}
		}
	}
	if sent.reserves(g.self.Name) {
		g.said = g.endLine(SessionNameTaken)
		return false
	}
	g.self.Map, g.self.MapSum, g.sent = source, sent.sum, sent
	g.file.lent = sent.entry(source, sent.sum)
	return true
}

// peerHolds reports that the joined player has the host's map.
func (g *netGame) peerHolds() bool {
	return g.held.Held && g.held.Choice == g.t.choice && g.held.Name == g.self.Map && g.held.Sum == g.self.MapSum
}

func (g *netGame) sendFile(m NetMapFile) {
	if err := g.t.answer(TurnPacket{Gen: g.gen, Player: g.slot(), File: &m}); err != nil {
		g.part(g.endLine(SessionLost))
	}
}

// wantMap has the joined player's own file of the host's map answer, or the
// kept copy of it, or asks for the host's.
func (g *netGame) wantMap(name string, sum, choice uint32) {
	g.fetch = nil
	if l := g.file.lent; l != nil && l.Source == name && l.received.sum == sum {
		g.holdMap(name, sum, choice)
		return
	}
	g.file.lent = nil
	hold := func(files netMapFiles, path string) bool {
		e, err := receivedEntry(name, files, sum)
		if err != nil {
			return false
		}
		if path != "" {
			useKeptMap(path)
		}
		g.file.lent = &e
		g.holdMap(name, sum, choice)
		return true
	}
	if files, err := g.f.looseFiles(name); err == nil && mapFileSum(files.whole()) == sum && hold(files, "") {
		return
	}
	if dir := keptMapDir(g.file.store); dir != "" {
		path := filepath.Join(dir, keptMapName(name, sum))
		if files, err := readKeptMap(path, sum); err == nil && hold(files, path) {
			return
		}
	}
	g.fetch = &mapFetch{name: name, sum: sum, choice: choice}
	g.sendFile(NetMapFile{Name: name, Sum: sum, Choice: choice})
}

// holdMap confirms the map. A running host checks the level only after
// distinguishing a new player from one taking his old seat.
func (g *netGame) holdMap(name string, sum, choice uint32) {
	if !g.kept {
		file := g.file
		file.skipLevel = g.peer != nil && g.peer.Running
		s, err := g.f.newMapSession(file, name)
		if err != nil {
			if !g.host && g.peer != nil && !g.peer.Running && g.t != nil {
				if reason := joinRefusalEnd(err); reason != SessionRefused {
					_ = g.t.Send(TurnPacket{Gen: g.gen, Player: g.slot(), End: reason})
				}
			}
			g.refuseMap(name, err)
			return
		}
		s.releaseLock()
	}
	g.sendFile(NetMapFile{Name: name, Sum: sum, Choice: choice, Held: true})
}

// takeFile is one packet of the map's way: the host's side answers, the joined
// player's side collects.
func (g *netGame) takeFile(m NetMapFile) {
	if g.host {
		switch {
		case m.Held:
			g.held = m
		case m.Name == g.self.Map && m.Sum == g.self.MapSum && g.t.asks(m):
			part, ok := g.sent.part(m, g.self)
			if !ok {
				_ = g.t.Send(TurnPacket{Gen: g.gen, Player: g.slot(), End: SessionNoMap})
				g.part(fmt.Sprintf(g.f.Words.Engine.Text("connect.nomap"), m.Name))
				return
			}
			g.sendFile(part)
		}
		return
	}
	if m.Name == netWorldFile {
		g.takeWorld(m)
		return
	}
	f := g.fetch
	if f == nil || m.Choice != f.choice || m.Name != f.name || m.Sum != f.sum {
		return
	}
	switch f.take(m) {
	case fetchWaits:
		g.sendFile(NetMapFile{Name: f.name, Sum: f.sum, Choice: f.choice, Offset: len(f.data)})
	case fetchWhole:
		g.fetch = nil
		files, broken := splitMapFiles(f.data, f.size)
		e, err := receivedEntry(f.name, files, f.sum)
		if err != nil {
			g.refuseMap(f.name, errNoSessionMap)
			return
		}
		g.file.lent = &e
		// A map the profile cannot keep is played from memory.
		if broken == nil {
			_ = g.f.keepMap(g.file.store, f.name, files)
		} else {
			tellNoDialogues(f.name, broken)
		}
		g.holdMap(f.name, f.sum, f.choice)
	case fetchFails:
		g.refuseMap(f.name, errNoSessionMap)
	}
}

// takeWorld is one packet of the running map's state, which the host sends
// without being asked; the whole of it opens the map.
func (g *netGame) takeWorld(m NetMapFile) {
	if g.peer == nil || !g.peer.Running {
		return
	}
	if g.world == nil {
		g.world = &mapFetch{name: g.peer.Map, sum: m.Sum}
	}
	var world *runningMap
	switch g.world.take(m) {
	case fetchWaits:
		return
	case fetchWhole:
		if s, err := unpackRunningMap(g.world.data); err == nil {
			world = s
		}
	}
	if world == nil {
		g.refuse(g.endLine(SessionLost))
		return
	}
	g.world = nil
	g.t.fetch(false)
	g.begin(world.Random, world)
}

// part is the part of the host's map and its dialogues the packet m asks for.
func (s sentMap) part(m NetMapFile, host SessionStart) (NetMapFile, bool) {
	b := s.whole
	if m.Name != host.Map || m.Sum != host.MapSum || s.source != m.Name || s.sum != m.Sum || m.Offset < 0 || m.Offset >= len(b) {
		return NetMapFile{}, false
	}
	m.Total, m.Map = len(b), s.size
	m.Data = b[m.Offset:min(m.Offset+netMapPart, len(b))]
	return m, true
}

// fetchState is how far a file is after one more packet.
type fetchState uint8

const (
	fetchWaits fetchState = iota
	fetchWhole
	fetchFails
)

// take adds the packet m, which must follow the last one.
func (f *mapFetch) take(m NetMapFile) fetchState {
	if m.Offset != len(f.data) || len(m.Data) == 0 || m.Total > netMapLimit+2*netDialoguesLimit || m.Offset+len(m.Data) > m.Total ||
		m.Map < 0 || m.Map > min(m.Total, netMapLimit) || m.Offset != 0 && (m.Total != f.total || m.Map != f.size) {
		return fetchFails
	}
	f.total, f.size, f.data = m.Total, m.Map, append(f.data, m.Data...)
	switch {
	case len(f.data) < f.total:
		return fetchWaits
	case mapFileSum(f.data) != f.sum:
		return fetchFails
	}
	return fetchWhole
}

// fetchLine tells the joined player which map comes and how much is here.
func (g *netGame) fetchLine() string {
	f := cmp.Or(g.fetch, g.world)
	if f == nil {
		return ""
	}
	return fmt.Sprintf(g.f.Words.Engine.Text("connect.fetchmap"), f.name, 100*len(f.data)/max(1, f.total))
}
