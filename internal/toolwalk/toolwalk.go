// Package toolwalk is what the developer tools share to open an install and to
// reach a town, a shop door and a definition table.
package toolwalk

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"againrom/pkg/formats/databin"
	"againrom/pkg/game"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// OpenInstall opens root's archives and loads the definitions they hold, for a
// tool that needs no front end.
func OpenInstall(root string) (*game.Archives, *game.Definitions, error) {
	archives, err := game.OpenArchives(root)
	if err != nil {
		return nil, nil, err
	}
	defs, err := game.LoadDefinitionsOf(archives.Containers, archives.Base.Profile)
	if err != nil {
		return nil, nil, err
	}
	return archives, defs, nil
}

// ArchivePath is explicit when the tool's own path flag gave one, else the
// install file rel under the asset root. flagName names that flag in the
// failure when there is no root.
func ArchivePath(assetsFlag, explicit, rel, flagName string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	root := game.ResolveAssetRoot(assetsFlag, os.Getenv("AGAINROM_ASSETS"))
	if root == "" {
		return "", fmt.Errorf("no asset root configured; pass -assets, set AGAINROM_ASSETS, or give %s", flagName)
	}
	return game.InstallFile(root, rel)
}

// TownWalk selects how OpenTown reaches a town.
type TownWalk struct {
	// Mercenary first tries the town that offers a mercenary an earlier
	// chapter enabled, finishing every chapter before it.
	Mercenary bool
	// Shop makes a town without a shop an error.
	Shop bool
}

// ArriveTown opens the town the campaign started in, with no mission finished.
func ArriveTown(f *game.FrontEnd) error {
	if f.Town == nil {
		return fmt.Errorf("the front end started with no town")
	}
	f.Town.Arrive()
	return nil
}

// OpenTown finishes the first campaign mission whose successor the registry
// marks as offering the town. It never plays the mission: FinishMission
// applies its declared outcome.
func OpenTown(f *game.FrontEnd, walk TownWalk) (int, error) {
	party := f.NextParty()
	if walk.Mercenary {
		if target, ok := mercenaryTownTarget(f.Campaign.Value()); ok {
			var prior []int
			for mission := range f.Campaign.Value().Chapters {
				if mission < target {
					prior = append(prior, mission)
				}
			}
			sort.Ints(prior)
			for _, mission := range prior {
				f.FinishMission(mission, party, nil, nil)
				party = f.NextParty()
			}
			if f.Town != nil && f.Town.Open() && f.Town.Chapter() == target {
				return target, nil
			}
		}
	}
	for n := 1; n < 200; n++ {
		offer, ok := f.Campaign.Value().NextMission(n)
		if !ok || !offer.Town {
			continue
		}
		f.FinishMission(n, party, nil, nil)
		if f.Town == nil || walk.Shop && f.Shop == nil {
			return 0, fmt.Errorf("mission %d declares a town and none opened", n)
		}
		return n, nil
	}
	return 0, fmt.Errorf("this install's campaign declares no town")
}

func mercenaryTownTarget(c game.Campaign) (int, bool) {
	for _, target := range c.Main {
		i := sort.SearchInts(c.Offered, target)
		if i >= len(c.Offered) || c.Offered[i] != target {
			continue
		}
		unlocked := make(map[int]bool)
		for mission, chapter := range c.Chapters {
			if mission >= target {
				continue
			}
			for _, typ := range chapter.EnableMercenary {
				unlocked[typ] = true
			}
		}
		for _, typ := range c.Chapters[target].Mercenaries {
			if unlocked[typ] && typ > 0 && typ <= len(c.MercenaryCount) && c.MercenaryCount[typ-1] > 0 {
				return target, true
			}
		}
	}
	return 0, false
}

// EnterRoom presses the square's own door whose row starts with name. It
// reports false, not an error, when the room lists no such door.
func EnterRoom(t ui.TownScreen, name string) (bool, error) {
	for i, row := range t.Rows() {
		if !row.Choosable || !strings.HasPrefix(strings.TrimSpace(row.Text), name) {
			continue
		}
		t.Choose(i)
		return true, nil
	}
	return false, nil
}

// EnterShop presses the square's SHOP door and pages the merchant's greeting
// to its end, which is where the shop room itself is standing. It reports
// false when the square lists no SHOP door.
func EnterShop(t ui.TownScreen) (bool, error) {
	pressed, err := EnterRoom(t, "SHOP")
	if err != nil || !pressed {
		return false, err
	}
	d, ok := t.(ui.TownDialogueScreen)
	if !ok {
		return true, nil
	}
	for i := 0; i < 32; i++ {
		if _, shown := d.TownDialogue(); !shown {
			return true, nil
		}
		d.AdvanceTownDialogue()
	}
	return false, fmt.Errorf("the merchant's greeting did not end")
}

// EnterShopDoor is EnterShop for a tool that has no use for a square without
// a shop door and fails on one.
func EnterShopDoor(t ui.TownScreen) error {
	pressed, err := EnterShop(t)
	if err == nil && !pressed {
		err = fmt.Errorf("the town square lists no shop door")
	}
	return err
}

// dataBinPath is the definition table's node inside the world archive,
// addressed below the archive's own identity.
const dataBinPath = "data/data.bin"

// ReadDataBin reads and parses the definition table out of the archive at
// path. It returns the table, its address and its byte length.
func ReadDataBin(path string) (*databin.File, string, int, error) {
	identity, err := vfs.Identity(path)
	if err != nil {
		return nil, "", 0, err
	}
	fsys, err := game.OpenContainers(path)
	if err != nil {
		return nil, "", 0, err
	}
	address := identity + "/" + dataBinPath
	b, err := fsys.ReadFile(address)
	if err != nil {
		return nil, "", 0, err
	}
	f, err := databin.Parse(b)
	if err != nil {
		return nil, "", 0, fmt.Errorf("%s: %w", address, err)
	}
	return f, address, len(b), nil
}
