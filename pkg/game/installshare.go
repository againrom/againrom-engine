package game

import (
	"fmt"
	"path/filepath"
	"slices"
	"sync"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/hostfile"
	"againrom/pkg/installpath"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// installShare is the install data every front end over one root reads the
// same way and never writes. Archives and decoded pictures are immutable;
// each front end owns its class descriptors. TestMain compares every share
// with a fresh read after the package's tests.
type installShare struct {
	archives      *Archives
	statics       *terrain.StaticSet
	staticsErr    error
	structures    *terrain.StructureSet
	structuresErr error
	units         *terrain.UnitSet
	unitsErr      error
	unitClasses   *data.UnitClasses
	unitSounds    map[int32]UnitSound
	// Read on a front end's first town.
	townSchool *lazyLoad[*ui.TownSchoolArt]
	townTavern *lazyLoad[*ui.TownTavernArt]
	townSquare *lazyLoad[*town.Art]
}

// installShareSlot builds one share at most once, even under concurrent
// front-end construction.
type installShareSlot struct {
	once  sync.Once
	share *installShare
	err   error
}

var installShares struct {
	mu    sync.Mutex
	slots map[string]*installShareSlot
}

// installShareKey names an install by its root and each required archive's
// size and modification time, and by the loose files read over them, so a
// rewritten one is a new share. A root whose archives cannot be stated has no
// key, and its front end reads its own copy, reporting whatever OpenArchives
// reports.
func installShareKey(root string) (string, bool) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", false
	}
	key := root + "|" + abs
	files := installpath.New(abs)
	for _, name := range base.ArchivesIn(files) {
		st, err := files.Stat(name)
		if err != nil || !hostfile.IsFile(st) {
			return "", false
		}
		key += fmt.Sprintf("|%s %d %d", name, st.Size(), st.ModTime().UnixNano())
	}
	for _, name := range []string{updateList, tableAddress, terrainCostsAddress, guardRangeAddress} {
		if st, err := files.Stat(name); err == nil {
			key += fmt.Sprintf("|%s %d %d", name, st.Size(), st.ModTime().UnixNano())
		}
	}
	return key, true
}

// loadInstallShare reads a share with no cache.
func loadInstallShare(root string) (*installShare, error) {
	return loadModInstallShare(root, mod.FileData{}, nil)
}

// loadModInstallShare reads a share with no cache whose archives serve the
// install files the mods carry, checked against the install, before anything
// is read from them. sounds is the sound archive the files of sfx/ go to.
// With no file it is loadInstallShare.
func loadModInstallShare(root string, files mod.FileData, sounds *SoundBank) (*installShare, error) {
	archives, err := OpenArchives(root)
	if err != nil {
		return nil, err
	}
	match, err := DetectBase(root)
	if err != nil {
		return nil, err
	}
	archives.Base = match
	if !files.Empty() {
		var snd *vfs.FS
		if sounds != nil {
			snd = sounds.src
		}
		b := newModFileLayer(archives, files.Order, snd)
		b.whole = files.Whole
		archives.mods = b
		if err := b.serveInstallFiles(archives, files.Files); err != nil {
			return nil, err
		}
	}
	return readInstallShare(archives, nil), nil
}

// readInstallShare reads the registries and the lazy town art of archives, as
// they are served now: the launch's and the editor's mod fork's one share.
// units is the unit set the caller already holds, nil to decode it.
func readInstallShare(archives *Archives, units *terrain.UnitSet) *installShare {
	s := &installShare{archives: archives}
	s.statics, s.staticsErr = LoadStatics(archives.Containers)
	s.structures, s.structuresErr = LoadStructures(archives.Containers)
	s.units, s.unitSounds, s.unitClasses, s.unitsErr = loadUnitRegistry(archives.Containers, units)
	square, src := TownDescription(archives.Base.Profile), archives.artSource()
	art := newTownArtLoads(square, src)
	s.townSchool, s.townTavern, s.townSquare = art.school, art.tavern, art.square
	return s
}

func cloneCandidateStatics(source *terrain.StaticSet) *terrain.StaticSet {
	if source == nil {
		return nil
	}
	out := *source
	classes := map[*terrain.StaticClass]*terrain.StaticClass{}
	var clone func(*terrain.StaticClass) *terrain.StaticClass
	clone = func(class *terrain.StaticClass) *terrain.StaticClass {
		if class == nil {
			return nil
		}
		if copy := classes[class]; copy != nil {
			return copy
		}
		copy := *class
		classes[class] = &copy
		copy.Frames = slices.Clone(class.Frames)
		copy.Timeline = slices.Clone(class.Timeline)
		copy.Dead = clone(class.Dead)
		return &copy
	}
	for i, class := range source.Classes {
		out.Classes[i] = clone(class)
	}
	return &out
}

func cloneCandidateStructures(source *terrain.StructureSet) *terrain.StructureSet {
	if source == nil {
		return nil
	}
	out := *source
	for i, class := range source.Classes {
		if class != nil {
			copy := *class
			copy.Frames = slices.Clone(class.Frames)
			copy.Timeline = slices.Clone(class.Timeline)
			copy.Rank = slices.Clone(class.Rank)
			out.Classes[i] = &copy
		}
	}
	return &out
}

// sharedInstall returns the process's share for root, building it on first
// use.
func sharedInstall(root string) (*installShare, error) {
	key, ok := installShareKey(root)
	if !ok {
		return loadInstallShare(root)
	}
	installShares.mu.Lock()
	if installShares.slots == nil {
		installShares.slots = map[string]*installShareSlot{}
	}
	slot := installShares.slots[key]
	if slot == nil {
		slot = &installShareSlot{}
		installShares.slots[key] = slot
	}
	installShares.mu.Unlock()
	slot.once.Do(func() { slot.share, slot.err = loadInstallShare(root) })
	return slot.share, slot.err
}
