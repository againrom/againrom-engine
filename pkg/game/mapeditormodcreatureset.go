package game

import (
	"fmt"
	"maps"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// creatureSetKey is the Creatures page's button that takes the set of the
// other game's creatures.
const creatureSetKey = "otherset"

// creatureSetTier is the tier the set takes of a creature both games have.
const creatureSetTier = 5

// creatureSetOf is the rule of the set, as Units rows of the other game: every
// creature whose sheet no class of this game draws (own), and of the others
// the fifth tier alone.
func creatureSetOf(creatures []otherCreature, own map[string]bool) (rows []int) {
	for _, c := range creatures {
		if !own[namefold.ArchivePath(c.sheet)] || c.face == creatureSetTier {
			rows = append(rows, c.row)
		}
	}
	return rows
}

// creatureSet is the set the Units palette's list of the other game gives;
// none when this game's classes do not read.
func (s *mapInspectionEdits) creatureSet() []int {
	creatures := s.otherCreatures()
	if len(creatures) == 0 {
		return nil
	}
	look := s.inspector.spellsLook()
	if look.sheets == nil {
		if a := s.inspector.archives; a == nil || a.Containers == nil {
			return nil
		}
		classes, err := loadUnitClasses(s.inspector.archives.Containers)
		if err != nil {
			return nil
		}
		look.sheets = map[string]bool{}
		for _, c := range classes.All() {
			look.sheets[namefold.ArchivePath(c.SpritePath())] = true
		}
	}
	return creatureSetOf(creatures, look.sheets)
}

// creatureSetCount is how many creatures of the set d lacks and holds.
func (at *fieldAt) creatureSetCount() (lacks, holds int) {
	n := once(at, creatureSetKey, func() (n [2]int) {
		for _, row := range at.s.creatureSet() {
			if _, _, held, err := otherCreatureKind.row(at.s, *at.d, row, false); err == nil && held {
				n[1]++
			} else {
				n[0]++
			}
		}
		return n
	})
	return n[0], n[1]
}

func showCreatureSetCount(at *pageAt) shown {
	lacks, holds := at.creatureSetCount()
	if lacks+holds == 0 {
		return nil
	}
	return at.line(ui.NoteInfo, fmt.Sprintf(at.label(), lacks, holds))
}

func showCreatureSet(at *pageAt) shown {
	if shut := at.otherShut(); shut != nil {
		return shut
	}
	lacks, _ := at.creatureSetCount()
	return at.only(lacks > 0, at.action)
}

// takeCreatureSet takes the set into the mod as one step, each creature
// through takeOther. A creature the mod holds stays as it is; one the game
// cannot build, or has no class number for, leaves no trace in the draft and
// is named with the reason. The note also names what this game lacks of the
// arms of those taken, and what the next save writes.
func takeCreatureSet(at *fieldAt) (*ui.InspectionDocument, error) {
	s, x := at.s, at.x
	if err := s.modPageGate(); err != nil {
		return nil, err
	}
	set := s.creatureSet()
	if len(set) == 0 {
		return nil, wordErr("editor.creatures.set.none")
	}
	note := ""
	doc, err := s.editKind(func(k kindFiles) error {
		d, err := s.heldRows(k.w.Project, nil, mod.CreaturesFile)
		if err != nil {
			return err
		}
		made, held, written := 0, 0, len(k.w.Project.Files)
		var left []string
		var told armsTold
		for _, n := range set {
			files := maps.Clone(k.w.Project.Files)
			next, key, changed, err := s.takeOther(otherCreatureKind, k.w, d, n)
			if err == nil && changed {
				err = s.creatureFits(k.w.Project, next.Creatures, key)
			}
			switch {
			case err != nil:
				k.w.Project.Files = files
				name, _, _ := otherCreatureKind.named(s, n)
				left = append(left, name+": "+x.inLanguage(err).Error())
			case changed:
				d = next
				made++
				if c, ok := s.otherCreature(n); ok {
					told.add(c.name, s.otherCreatureArms(c))
				}
			default:
				held++
			}
		}
		note = fmt.Sprintf(x.word("editor.creatures.set.taken"), made, held)
		if len(left) > 0 {
			note += " " + fmt.Sprintf(x.word("editor.creatures.set.left"), strings.Join(left, "; "))
		}
		if made > 0 {
			note += told.text(x) + " " + fmt.Sprintf(x.word("editor.creatures.set.save"), len(k.w.Project.Files)-written)
		}
		return nil
	})
	s.importNote = ""
	if err == nil {
		s.importNote, s.saveNote = note, note
	}
	return doc, err
}

// creatureFits is why the game cannot take row key of d in project: its class does not
// build, or the creatures of the mod and of the mods it stands on leave it no
// class number.
func (s *mapInspectionEdits) creatureFits(project *editorModDocument, d mod.CreatureData, key string) error {
	base := s.inspector.contextBase()
	held, err := s.heldRows(project, nil, mod.SpellsFile)
	if err != nil {
		return err
	}
	keys := mod.CreatureIDs(d)
	if m := s.inspector.mod; m != nil && m.loaded != nil {
		for held := range mod.CreatureIDs(m.loaded.Creatures) {
			keys[held] = 0
		}
	}
	if _, err := modClassIDs(firstFreeCreatureID(base.units, base.table.Units), len(keys), "creatures", false); err != nil {
		return wordErr("editor.creatures.set.full")
	}
	for _, r := range d.Creatures {
		if r.Key == key {
			if _, err := buildModCreature(0, r, r.Name); err != nil {
				return err
			}
			_, _, err := creatureArms(base.table.BringSpells(held.Spells), r, 0)
			return err
		}
	}
	return nil
}
