package game

import (
	"image"
	"strconv"
	"strings"

	"againrom/pkg/ui"
)

// townDialogueState is the page of a town talk; shown is set once a part
// reads.
type townDialogueState struct {
	ui.MusicCue
	text        string
	tag         string
	displayPart int
	shown       bool
	hasPortrait bool
	portrait    bool
	speaker     int
	tips        int
	face        *image.RGBA
	faceWindow  image.Rectangle
	closeTips   int
	// voices are a loaded talk's voices by part from 1, nil for a talk
	// whose speech its text names; giver is the NPC record a mission
	// report's talk row names, 0 for none; standFace is the face a building
	// line shows where its text names no speaker.
	voices    []string
	giver     int
	standFace int
}

// dialogueDefaultText is the English text used on the opening page in both
// games (DLG-WIN-001, DIALOGUE-049, R2-ENGINE-5833). When the hero has
// no matching first part, the page keeps this text and stays silent.
// Pressing OK still looks for the second part.
const dialogueDefaultText = "Nothing to say"

func newTownDialogue(payload []byte) townDialogueState {
	return townDialogueState{text: dialogueDefaultText, hasPortrait: EventHasSpeaker(dialoguePayload(payload)), portrait: EventHasSpeaker(dialoguePayload(payload))}
}

// townTalkLowestPart is the town talk's lowest part; the shared scan answers
// part 0 too.
const townTalkLowestPart = 1

// lookup is the town talk's one part lookup. The accepted tag sets the tips
// even when its words fail; the profile's standing face picks the speaker.
func (d *townDialogueState) lookup(c talkCursor, audience EventAudience, p townTalkProfile) bool {
	if c.part < townTalkLowestPart {
		return false
	}
	var note func(tag string)
	if p.standingFace {
		note = func(tag string) {
			speaker, named := tagSpeaker(tag)
			d.portrait = named
			if named {
				d.speaker = speaker
			}
		}
	}
	r := c.read(audience, note)
	if tips, ok := r.tips(); ok {
		d.tips = tips
	}
	if !r.ok {
		return false
	}
	d.text, d.tag, d.displayPart, d.shown = r.text, r.tag, c.part, true
	d.QueueMusicTune(r.musicTune())
	if !p.standingFace {
		d.speaker, d.portrait = tagSpeaker(r.tag)
		if !d.portrait {
			d.face, d.faceWindow = nil, image.Rectangle{}
		}
	} else if _, named := tagSpeaker(r.tag); !named && d.speaker == 0 && d.standFace != 0 {
		// A building's own line speaks with its keeper's face where the text
		// names no speaker.
		d.speaker, d.portrait, d.hasPortrait = d.standFace, true, true
	}
	return true
}

func dialogueInteger(s string) (int, bool) {
	s = strings.TrimLeft(s, " \t\r\n\v\f")
	end := 0
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		end++
	}
	start := end
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if start == end {
		return 0, false
	}
	v, err := strconv.ParseInt(s[:end], 10, 32)
	return int(v), err == nil
}
