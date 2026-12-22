package ui

import (
	"bytes"
	"image"
	"reflect"
	"strconv"
	"testing"

	"againrom/pkg/render/text"
)

func resistanceHeadingSubject() PanelSubject {
	w := AuthoredWords()
	w.PanelCaptions[27], w.PanelCaptions[28], w.PanelCaptions[183] = "SLOT27", "RIGHT28", "SLOT183"
	w.Hover[168], w.Hover[188], w.Hover[169] = "SKILL HELP", "WEAPON RESISTANCE HELP", "ELEMENT HELP"
	return PanelSubject{
		ID: 9, Name: "Subject", DetailSet: true, DetailLevel: 7, Words: w,
		Char: UnitCharacter{
			Known: true, Band: CharacterBandCreature,
			Skills:     [PanelSkillSlots]int{91, 12, 23, 34, 45, 56},
			Protection: [5]int{67, 78, 89, 90, 11},
		},
	}
}

type resistanceLayoutFixture struct {
	name string
	make func() PanelLayout
}

func resistanceLayouts() []resistanceLayoutFixture {
	return []resistanceLayoutFixture{
		{"authored", AuthoredPanelLayout},
		{"compact", func() PanelLayout { return CompactPanelLayout(nil) }},
		{"compact face", func() PanelLayout { return CompactPanelLayout(cardColumnsBackground()) }},
	}
}

func TestCreatureResistanceHeadingEditionAndPersonControls(t *testing.T) {
	for _, layout := range resistanceLayouts() {
		for _, rule := range []struct {
			name    string
			enabled bool
		}{
			{"first game", true},
			{"second game", false},
		} {
			for _, subject := range []struct {
				name string
				band CharacterBand
				hero bool
				mage bool
			}{
				{"creature", CharacterBandCreature, false, false},
				{"human", CharacterBandPerson, false, false},
				{"hero fighter", CharacterBandPerson, true, false},
				{"hero mage", CharacterBandPerson, true, true},
			} {
				t.Run(layout.name+"/"+rule.name+"/"+subject.name, func(t *testing.T) {
					l, font, s := layout.make(), panelFont(), resistanceHeadingSubject()
					s.CreatureSkillsHeadingHelpKept = !rule.enabled
					s.Char.Band, s.Char.Mage = subject.band, subject.mage
					if subject.hero {
						s.OriginalPanel = OriginalPanelActor{Known: true, Flags: 0x1}
					}
					wantLabel, wantSlot, wantHelp := "SLOT27", 168, "SKILL HELP"
					if subject.band == CharacterBandCreature {
						wantLabel = "RIGHT28"
						if rule.enabled {
							wantSlot, wantHelp = 188, "WEAPON RESISTANCE HELP"
						}
					}
					found := false
					lines := panelLines(l, font, s)
					for _, line := range lines {
						if line.field != PanelFieldSkillsHeading {
							continue
						}
						found = true
						if line.label != wantLabel {
							t.Errorf("drawn left heading = %q, want %q", line.label, wantLabel)
						}
						if !line.right || line.rightLabel != "RIGHT28" || line.value != "" || line.rightValue != "" {
							t.Errorf("heading pair = %+v, want unchanged empty values and RIGHT28", line)
						}
					}
					if !found {
						t.Fatal("left heading was not drawn")
					}
					if got := panelTooltipSlot(PanelFieldSkillsHeading, s); got != wantSlot {
						t.Errorf("left heading hover slot = %d, want %d", got, wantSlot)
					}
					if got := panelTooltipSlot(PanelFieldResistHeading, s); got != 169 {
						t.Errorf("right heading hover slot = %d, want 169", got)
					}
					v := TownCharacterView{Subject: s, HasSubject: true, Statistics: true,
						Font: font, CardLayout: &l, PaneRect: image.Rect(0, 0, 400, 400)}
					for _, line := range panelLines(v.statsLayout(), font, s) {
						if line.field != PanelFieldSkillsHeading {
							continue
						}
						at := line.at.Add(image.Pt(line.leftIndent, 0))
						if got := characterStatsTooltip(v, s.Words, at); !reflect.DeepEqual(got.lines, []string{wantHelp}) {
							t.Errorf("painted left heading hover = %v, want %q", got.lines, wantHelp)
						}
						at = line.at.Add(image.Pt(line.rightX, 0))
						if got := characterStatsTooltip(v, s.Words, at); !reflect.DeepEqual(got.lines, []string{"ELEMENT HELP"}) {
							t.Errorf("painted right heading hover = %v, want ELEMENT HELP", got.lines)
						}
					}
					values := 0
					for _, line := range lines {
						slot, ok := panelSkillSlot(line.field)
						if !ok || slot == 0 {
							continue
						}
						values++
						if line.value != strconv.Itoa(s.Char.Skills[slot]) || !line.right || line.rightValue != strconv.Itoa(s.Char.Protection[slot-1]) {
							t.Errorf("weapon/element row %d changed: %+v", slot, line)
						}
					}
					if values != 5 {
						t.Errorf("drawn weapon/element rows = %d, want 5", values)
					}
				})
			}
		}
	}
}

func TestCreatureResistanceHeadingPreservesKnowledgeGates(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, band := range []CharacterBand{CharacterBandCreature, CharacterBandPerson} {
			for _, known := range []bool{false, true} {
				for level := 0; level <= 7; level++ {
					s := resistanceHeadingSubject()
					s.CreatureSkillsHeadingHelpKept = !enabled
					s.Char.Band, s.Char.Known, s.DetailLevel = band, known, level
					for _, field := range []PanelField{
						PanelFieldSkillsHeading, PanelFieldSkillBlade, PanelFieldSkillAxe,
						PanelFieldSkillBludgeon, PanelFieldSkillPike, PanelFieldSkillShooting,
					} {
						if _, got := panelText(s, field); got != (known && level == 7) {
							t.Errorf("rule %v band %d known %v level %d field %d visibility = %v", enabled, band, known, level, field, got)
						}
					}
					for _, field := range []PanelField{
						PanelFieldResistHeading, PanelFieldProtFire, PanelFieldProtWater,
						PanelFieldProtAir, PanelFieldProtEarth, PanelFieldProtAstral,
					} {
						if _, got := panelText(s, field); got != (known && level >= 6) {
							t.Errorf("rule %v band %d known %v level %d field %d visibility = %v", enabled, band, known, level, field, got)
						}
					}
				}
			}
		}
	}
}

func TestCreatureResistanceHeadingUsesRightCaptionPath(t *testing.T) {
	for _, caption := range []string{"INSTALLED28", "\x91\x8e\x8f\x90\x8e\x92\x88\x82\x8b\x85\x8d\x88\x85", ""} {
		for _, layout := range resistanceLayouts() {
			t.Run(layout.name+"/"+caption, func(t *testing.T) {
				s := resistanceHeadingSubject()
				s.CreatureSkillsHeadingHelpKept = false
				s.Words.PanelCaptions[28] = caption
				want := panelLabel(s, PanelFieldResistHeading, "RESISTANCE")
				if got := panelLabel(s, PanelFieldSkillsHeading, "SKILLS"); got != want {
					t.Errorf("left caption path = %q, right caption path = %q", got, want)
				}
				found := false
				for _, line := range panelLines(layout.make(), panelFont(), s) {
					if line.field == PanelFieldSkillsHeading {
						found = true
						if line.label != want || line.rightLabel != want {
							t.Errorf("drawn headings = %q/%q, want %q/%q", line.label, line.rightLabel, want, want)
						}
					}
				}
				if !found {
					t.Fatal("left heading was not drawn")
				}
			})
		}
	}
}

// The two games draw one card: the help kept on the left heading changes no
// pixel, and a creature's left heading is the slot-28 caption in the card font.
func TestCreatureResistanceHeadingIsOneCardInBothGames(t *testing.T) {
	for _, layout := range resistanceLayouts() {
		t.Run(layout.name, func(t *testing.T) {
			l, font, s := layout.make(), panelFont(), resistanceHeadingSubject()
			for _, band := range []CharacterBand{CharacterBandCreature, CharacterBandPerson} {
				first := s
				first.Char.Band, first.CreatureSkillsHeadingHelpKept = band, false
				second := first
				second.CreatureSkillsHeadingHelpKept = true
				a, b := RenderCharacterPanel(l, font, first), RenderCharacterPanel(l, font, second)
				if a == nil || b == nil || a.Bounds() != b.Bounds() || !bytes.Equal(a.Pix, b.Pix) {
					t.Fatalf("band %d: the two games' cards differ", band)
				}
				if band != CharacterBandCreature {
					continue
				}
				blank := first
				blank.Words.PanelCaptions[28] = " "
				want := RenderCharacterPanel(l, font, blank)
				ink := l.LabelColor
				if l.CompactCard {
					ink = characterCardHeading
				}
				for _, line := range panelLines(l, font, first) {
					if line.field == PanelFieldSkillsHeading {
						font.Draw(want, s.Words.PanelCaptions[28], line.at.X+line.leftIndent, line.at.Y, ink)
						font.Draw(want, s.Words.PanelCaptions[28], line.at.X+line.rightX, line.at.Y, ink)
					}
				}
				if !bytes.Equal(a.Pix, want.Pix) {
					t.Fatal("the creature card differs from independently painted slot-28 captions")
				}
			}
		})
	}
}

func TestCreatureResistanceHeadingHoverWithVisibleCombat(t *testing.T) {
	font := panelFont()
	for k := range font.Glyphs {
		g := &font.Glyphs[k]
		g.Height = 10
		g.Pixels = make([]text.Pixel, g.Width*g.Height)
		if k != 0 {
			g.Pixels[(k%g.Height)*g.Width+(k/g.Height)%g.Width] = text.Pixel{Level: text.MaxLevel, Painted: true}
		}
	}
	s := resistanceHeadingSubject()
	s.CreatureSkillsHeadingHelpKept = false
	s.Combat = UnitCombat{Known: true, DamageBase: 4, DamageSpread: 2, ToHit: 5, Defence: 6, Absorption: 7}
	s.Words.Hover[162], s.Words.Hover[164] = "ATTACK HELP", "DEFENSE HELP"
	l := CompactPanelLayout(cardColumnsBackground())
	v := TownCharacterView{Subject: s, HasSubject: true, Statistics: true,
		Font: font, CardLayout: &l, PaneRect: image.Rect(0, 0, 160, 242)}
	var heading, attack panelLine
	foundHeading, foundAttack := false, false
	for _, line := range panelLines(v.statsLayout(), font, s) {
		switch line.field {
		case PanelFieldSkillsHeading:
			heading, foundHeading = line, true
		case PanelFieldToHit:
			attack, foundAttack = line, true
		}
	}
	left := heading.at.X + heading.leftIndent
	if !foundHeading || !foundAttack || left != 6 || attack.at.X+attack.leftIndent != left ||
		heading.at.Y-attack.at.Y != 14 || attack.at.Y+font.Height() > heading.at.Y {
		t.Fatalf("fixture does not separate the combat row from the heading: heading=%+v attack=%+v", heading, attack)
	}
	check := func(name string, view TownCharacterView, at image.Point, slot int) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			if got := characterStatsTooltip(view, s.Words, at); !reflect.DeepEqual(got.lines, []string{s.Words.Hover[slot]}) {
				t.Errorf("point %v hover = %v, want slot %d (%q)", at, got.lines, slot, s.Words.Hover[slot])
			}
		})
	}
	w, _ := font.Measure(heading.label)
	check("creature heading top-left", v, image.Pt(left, heading.at.Y), 188)
	check("creature heading top-right", v, image.Pt(left+w-1, heading.at.Y), 188)
	check("creature heading last-row", v, image.Pt(left, heading.at.Y+font.Height()-1), 188)
	check("attack above heading", v, image.Pt(left, attack.at.Y+font.Height()-1), 162)
	right := heading.at.X + heading.rightX
	check("right heading top unchanged", v, image.Pt(right, heading.at.Y), 169)
	check("right heading last-row unchanged", v, image.Pt(right, heading.at.Y+font.Height()-1), 169)
	human := v
	human.Subject.Char.Band = CharacterBandPerson
	check("human heading unchanged", human, image.Pt(left, heading.at.Y), 168)
	second := v
	second.Subject.CreatureSkillsHeadingHelpKept = true
	check("second-game heading help unchanged", second, image.Pt(left, heading.at.Y), 168)
}

func TestCreatureResistanceHeadingRuleReachesSelectedAndInspectedSubjects(t *testing.T) {
	s := resistanceHeadingSubject()
	e := MapEntity{ID: s.ID, Name: s.Name, Life: LifeAlive, Char: s.Char, Combat: s.Combat}
	v := &Viewer{panelLayout: CompactPanelLayout(nil), entities: []MapEntity{e}, sel: selection{e.ID}, words: s.Words}
	for _, preserve := range []bool{false, true, false} {
		v.SetCreatureSkillsHeadingHelpKept(preserve)
		serial := v.panelSerial
		layout := AuthoredPanelLayout()
		layout.CreatureSkillsHeadingHelpKept = !preserve
		v.SetPanelLayout(layout)
		v.SetCharacterPaneArt(TownPane{}, TownPane{}, nil)
		if v.panelLayout.CreatureSkillsHeadingHelpKept != preserve || v.panelSerial != serial+2 {
			t.Fatalf("rule %v did not survive layout/art changes and invalidate the card", preserve)
		}
		selected, ok := v.panelSubject()
		if !ok || selected.CreatureSkillsHeadingHelpKept != preserve {
			t.Fatalf("selected subject did not receive rule %v: %+v", preserve, selected)
		}
		inspected, ok := v.inspectionPanel(InspectionSubject{Kind: InspectionUnit, ID: e.ID})
		if !ok || inspected.CreatureSkillsHeadingHelpKept != preserve {
			t.Fatalf("inspected subject did not receive rule %v: %+v", preserve, inspected)
		}
		inspected.Selected = selected.Selected
		if !reflect.DeepEqual(inspected, selected) {
			t.Fatal("selected and inspected subjects differ outside the selection count")
		}
	}
}
