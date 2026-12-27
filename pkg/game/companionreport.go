package game

import "againrom/pkg/sim"

// eventAudience is the audience an event text of this mission is read for:
// the mission's, whose speaker half derives every hero speaker's sex from the
// starting hero, read with the tag row of the mission's campaign. A speaker is
// present while an on-map unit carries its key; only a row with presence gates
// asks.
func (mw *mapWorld) eventAudience(int) EventAudience {
	m := mw.mission
	return missionEventAudience(m.audience, m.campaign().eventTags, m.npcKeys, mw.world)
}

func missionEventAudience(audience EventAudience, tags eventTags, keys map[sim.EntityID]uint16, w *sim.World) EventAudience {
	audience.tags = tags
	audience.NPCPresent = func(npc int) bool {
		if npc < 0 || npc > 65535 {
			return false
		}
		for id, key := range keys {
			if int(key) == npc {
				if actor, exists := w.Entity(id); exists && !actor.OffMap {
					return true
				}
			}
		}
		return false
	}
	return audience
}
