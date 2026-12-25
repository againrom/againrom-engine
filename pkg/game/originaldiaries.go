package game

import (
	"fmt"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func savDiaryEntriesToSaved(entries []sav.DiaryEntry) []sim.SavedDiaryEntry {
	if len(entries) == 0 {
		return nil
	}
	out := make([]sim.SavedDiaryEntry, len(entries))
	for i, e := range entries {
		out[i] = sim.SavedDiaryEntry{Index: e.Index, Count: e.Count, Remaining: e.Remaining}
	}
	return out
}

func savedDiaryEntriesToSav(entries []sim.SavedDiaryEntry) []sav.DiaryEntry {
	if len(entries) == 0 {
		return nil
	}
	out := make([]sav.DiaryEntry, len(entries))
	for i, e := range entries {
		out[i] = sav.DiaryEntry{Index: e.Index, Count: e.Count, Remaining: e.Remaining}
	}
	return out
}

// savedDiaryOf is owner's Diary d as the World holds it.
func savedDiaryOf(owner sim.SavedDiaryOwner, d sav.Diary) sim.SavedDiary {
	return sim.SavedDiary{Owner: owner, Length: d.Length, Entries: savDiaryEntriesToSaved(d.Entries),
		CountTail: d.CountTail, WordTail: d.WordTail}
}

// savDiaryOf is the World's Diary d as a record holds it, without its Self.
func savDiaryOf(d sim.SavedDiary) sav.Diary {
	return sav.Diary{Length: d.Length, Entries: savedDiaryEntriesToSav(d.Entries), CountTail: d.CountTail, WordTail: d.WordTail}
}

// applyOriginalDiaries is shared by both original LOAD doors, called after
// admitOriginalActorRegistry and before restoreOriginalActors: a
// Humanoid-owned Diary's owner resolves to a live EntityID through
// registryTarget (SAV-669). It must also run before
// restoreOriginalActorStock (originalholdings.go): that call's own staging
// round trip carries whatever this call already applied through the wire
// form's own carried-resume span (Form85) rather than a priming call, but
// the value still has to be on ms.World before that round trip's own encode,
// on applyOriginalProjectiles' own ordering standing
// (originalprojectiles.go).
//
// playerRec and chars are PartyWalk's own two returns (SAV-PLAYER-028,
// SAV-DIARY-042), walked independently of RestoreParty's own
// persistent-filtered, reordered ms.Party: SAV-669 finds every one of 132
// corpus Humanoid-owned Diaries reachable through this same raw list,
// filtered party membership or not, so nothing here depends on which
// characters RestoreParty kept. chars may repeat one archive record more
// than once (PartyWalk's own contract); this dedupes by Character.Off before
// resolving an owner, on f.Party()'s own precedent for the same list.
func applyOriginalDiaries(ms *Mission, playerRec *sav.Record, chars []sav.Character, r *OriginalSaveResume, table *mapload.Table) error {
	if ms == nil || ms.World == nil {
		return fmt.Errorf("original diaries: mission has no world")
	}
	var diaries []sim.SavedDiary
	playerDiary, hasPlayer, err := sav.PlayerDiary(playerRec)
	if err != nil {
		return fmt.Errorf("original diaries: %w", err)
	}
	if hasPlayer {
		diaries = append(diaries, savedDiaryOf(sim.SavedDiaryOwner{Player: true}, playerDiary))
	} else if grades, found := killGradeDiary(playerRec, table); found {
		diaries = append(diaries, grades)
	}
	seen := make(map[int]bool, len(chars))
	for _, c := range chars {
		if seen[c.Off] || !c.HasDiary {
			continue
		}
		seen[c.Off] = true
		bound, terr := registryTarget(ms, c.Off)
		if terr != nil {
			return fmt.Errorf("original diaries: %w", terr)
		}
		if bound == nil {
			continue // Not an admitted living actor: dead, excluded, or otherwise not joined.
		}
		diaries = append(diaries, savedDiaryOf(sim.SavedDiaryOwner{Actor: bound.ID}, c.Diary))
	}
	if err := ms.World.ImportOriginalDiaries(diaries); err != nil {
		return fmt.Errorf("original diaries: %w", err)
	}
	if r != nil {
		r.DiariesApplied = true
	}
	return nil
}
