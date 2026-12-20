package mod

import (
	"maps"
	"slices"

	"againrom/pkg/herokind"
)

// ValidateCampaign checks the merged declarations against the install's sections.
func (d MissionData) ValidateCampaign(main, side, offered []int, auto map[int]int, retained ...map[int]int) error {
	known := append(slices.Clone(main), side...)
	known = append(known, offered...)
	installed := slices.Clone(known)
	links := make(map[int]int, len(auto))
	for n, next := range auto {
		links[n] = next
	}
	for _, m := range d.Missions {
		if !m.Campaign() {
			continue
		}
		at := Source{Mod: m.Mod, File: m.File, Line: m.Line}
		if !slices.Contains(known, m.Number) {
			if m.Kind == MissionReplace {
				return at.Errorf("number %d is no mission of this install's campaign", m.Number)
			}
			if m.Kind != MissionCampaign || m.Map == "" {
				return at.Errorf("unknown mission %d; an added campaign mission needs a map", m.Number)
			}
			if m.Number%10 == 0 {
				return at.Errorf("added mission %d must be side-numbered (not a multiple of 10)", m.Number)
			}
			known = append(known, m.Number)
		}
	}
	for _, m := range d.Missions {
		at := m.linkSource()
		for _, l := range m.AutoLinks() {
			if !slices.Contains(known, l.Mission) {
				return at.Errorf("AutoGetMission names unknown mission %d", l.Mission)
			}
			if slices.Contains(installed, l.Mission) && !slices.Contains(main, l.Mission) {
				return at.Errorf("AutoGetMission names installed side mission %d; use a later main mission or an added mission", l.Mission)
			}
		}
	}
	// Each starting hero plays one chain: the links of the rows as his
	// variants choose them. The checks below run on every hero's chain, so
	// they reach every variant a hero can take.
	reached := map[int]bool{}
	for _, k := range herokind.PictureOrder {
		chain := maps.Clone(links)
		for _, m := range d.Missions {
			if !m.SetsLink() {
				continue
			}
			delete(chain, m.Number)
			if next, ok := m.LinkFor(k); ok {
				chain[m.Number] = next
			}
		}
		if err := d.checkChain(chain, installed, main, len(known), retained...); err != nil {
			return err
		}
		maps.Copy(reached, LinkReached(installed, chain, len(known)))
	}
	for _, m := range d.Missions {
		if m.Campaign() && !slices.Contains(installed, m.Number) && !reached[m.Number] && !slices.Contains(d.HandedOut, m.Number) {
			return Source{Mod: m.Mod, File: m.File, Line: m.Line}.Errorf("added mission %d is not reached by AutoGetMission or handed out by a town row", m.Number)
		}
	}
	return nil
}

// linkSource is where the row's AutoGetMission stands, its row where the
// line is not known.
func (m Mission) linkSource() Source {
	at := Source{Mod: m.Mod, File: m.File, Line: m.AutoLine}
	if at.Line == 0 {
		at.Line = m.Line
	}
	return at
}

// checkChain refuses a cycle of links and a link that leads back to or
// below the main mission the campaign stands on.
func (d MissionData) checkChain(links map[int]int, installed, main []int, limit int, retained ...map[int]int) error {
	for _, m := range d.Missions {
		if !m.SetsLink() {
			continue
		}
		seen := map[int]bool{m.Number: true}
		for n := m.Number; ; {
			next, ok := links[n]
			if !ok {
				break
			}
			if seen[next] {
				return m.linkSource().Errorf("AutoGetMission cycle from mission %d through mission %d", m.Number, next)
			}
			seen[next], n = true, next
		}
	}
	for _, root := range installed {
		current := root / 10 * 10
		if len(retained) != 0 {
			if main, ok := retained[0][root]; ok {
				current = main
			}
		}
		for n, steps := root, 0; steps <= limit; steps++ {
			next, ok := links[n]
			if !ok {
				break
			}
			if next <= current {
				if m, ok := d.CampaignMission(n); ok && m.SetsLink() {
					return m.linkSource().Errorf("AutoGetMission %d is not above current main mission %d", next, current)
				}
			}
			if slices.Contains(main, next) {
				current = next
			}
			n = next
		}
	}
	return nil
}

// LinkReached are the missions the roots and the AutoGetMission links from
// them reach, each chain followed for at most limit steps. A mission only a
// town row hands out is no link's target and is not in it.
func LinkReached(roots []int, links map[int]int, limit int) map[int]bool {
	reached := map[int]bool{}
	for _, root := range roots {
		for n, steps := root, 0; steps <= limit; steps++ {
			reached[n] = true
			next, ok := links[n]
			if !ok {
				break
			}
			n = next
		}
	}
	return reached
}
