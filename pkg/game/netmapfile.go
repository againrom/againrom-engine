package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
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
// Data of Total bytes, and Held tells the host that he has the file.
type NetMapFile struct {
	Name          string
	Sum           uint32
	Held          bool   `json:",omitempty"`
	Offset, Total int    `json:",omitempty"`
	Data          []byte `json:",omitempty"`
}

// mapFetch is the map the joined player is being sent.
type mapFetch struct {
	name  string
	sum   uint32
	total int
	data  []byte
}

// mapFileSum is the 32-bit sum of a map file's dwords.
func mapFileSum(b []byte) uint32 {
	var sum uint32
	for ; len(b) >= 4; b = b[4:] {
		sum += binary.LittleEndian.Uint32(b)
	}
	for i, c := range b {
		sum += uint32(c) << (8 * i)
	}
	return sum
}

// receivedMap is a map file another player's game sent, held for this run of
// the game and never written to the install (DIV-7208).
type receivedMap struct{ data []byte }

func (m *receivedMap) Read(string) ([]byte, error) { return bytes.Clone(m.data), nil }

// receivedName lists a received map under its name.
type receivedName struct {
	*receivedMap
	name string
}

func (m receivedName) Names() []string { return []string{m.name} }

// looseMap is the file of the loose map source names.
func (in *InstallResources) looseMap(source string) ([]byte, error) {
	i := slices.IndexFunc(in.Maps, func(e MapEntry) bool { return !e.FromArchive && e.Mission == 0 && e.Source == source })
	if i < 0 {
		return nil, fmt.Errorf("%s %w", source, errNoSessionMap)
	}
	return in.mapBytes(in.Maps[i])
}

// takeMap lists a received map in place of the player's own of that name.
func (in *InstallResources) takeMap(name string, data []byte) error {
	if !namefold.Component(name) {
		return fmt.Errorf("%q names no map file", name)
	}
	m := &receivedMap{data: data}
	e := BuildMapList(receivedName{m, name}, nil)[0]
	if e.Err != nil {
		return e.Err
	}
	e.received = m
	i := slices.IndexFunc(in.Maps, func(o MapEntry) bool {
		return !o.FromArchive && o.Mission == 0 && namefold.HostEqual(o.Source, name)
	})
	if i < 0 {
		in.Maps = append(in.Maps, e)
	} else {
		in.Maps[i] = e
	}
	return nil
}

// setMap makes source the host's map with the sum of its file.
func (g *netGame) setMap(source string) {
	g.self.Map, g.self.MapSum = source, 0
	if b, err := g.f.looseMap(source); err == nil {
		g.self.MapSum = mapFileSum(b)
	}
}

// peerHolds reports that the joined player has the host's map.
func (g *netGame) peerHolds() bool {
	return g.held.Held && g.held.Name == g.self.Map && g.held.Sum == g.self.MapSum
}

func (g *netGame) sendFile(m NetMapFile) {
	if err := g.t.Send(TurnPacket{Gen: g.gen, Player: g.slot(), File: &m}); err != nil {
		g.refuse(g.f.Words.Engine.Text("session.net.lost"))
	}
}

// wantMap has the joined player's own file of the host's map answer, or asks
// for the host's.
func (g *netGame) wantMap(name string, sum uint32) {
	if g.fetch != nil && g.fetch.name == name && g.fetch.sum == sum {
		return
	}
	g.fetch = nil
	if b, err := g.f.looseMap(name); err == nil && mapFileSum(b) == sum {
		g.holdMap(name, sum)
		return
	}
	g.fetch = &mapFetch{name: name, sum: sum}
	g.sendFile(NetMapFile{Name: name, Sum: sum})
}

// holdMap tells the host that the map is here, once the joined character may
// enter it.
func (g *netGame) holdMap(name string, sum uint32) {
	if g.gen == 0 {
		s, err := g.f.newMapSession(g.file, name)
		if err != nil {
			g.refuseMap(name, err)
			return
		}
		s.releaseLock()
	}
	g.sendFile(NetMapFile{Name: name, Sum: sum, Held: true})
}

// takeFile is one packet of the map's way: the host's side answers, the joined
// player's side collects.
func (g *netGame) takeFile(m NetMapFile) {
	if g.host {
		switch {
		case m.Held:
			g.held = m
		case m.Name == g.self.Map && m.Sum == g.self.MapSum:
			b, err := g.f.looseMap(m.Name)
			if err != nil || m.Offset < 0 || m.Offset >= len(b) {
				g.refuseMap(m.Name, errNoSessionMap)
				return
			}
			m.Total = len(b)
			m.Data = b[m.Offset:min(m.Offset+netMapPart, len(b))]
			g.sendFile(m)
		}
		return
	}
	f := g.fetch
	if f == nil || m.Name != f.name || m.Sum != f.sum {
		return
	}
	if m.Offset != len(f.data) || len(m.Data) == 0 || m.Total > netMapLimit || m.Offset+len(m.Data) > m.Total {
		g.refuseMap(f.name, errNoSessionMap)
		return
	}
	f.total, f.data = m.Total, append(f.data, m.Data...)
	if len(f.data) < f.total {
		g.sendFile(NetMapFile{Name: f.name, Sum: f.sum, Offset: len(f.data)})
		return
	}
	g.fetch = nil
	if mapFileSum(f.data) != f.sum || g.f.takeMap(f.name, f.data) != nil {
		g.refuseMap(f.name, errNoSessionMap)
		return
	}
	g.holdMap(f.name, f.sum)
}

// fetchLine tells the joined player which map comes and how much is here.
func (g *netGame) fetchLine() string {
	if g.fetch == nil {
		return ""
	}
	return fmt.Sprintf(g.f.Words.Engine.Text("connect.fetchmap"), g.fetch.name, 100*len(g.fetch.data)/max(1, g.fetch.total))
}
