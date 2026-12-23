package ui

import (
	"strconv"
	"strings"
)

// InspectionDialogues is implemented by edits whose host holds the map's
// interactive dialogues, one file each: it lists them, reads one, writes one
// with every condition and action node its replies name as one edit, removes
// one that no trigger uses, and says which triggers use one.
type InspectionDialogues interface {
	DialogueNames() []string
	ReadDialogue(name string) (DialogueData, error)
	// WriteDialogue writes the dialogue; a refusal names the check it broke.
	WriteDialogue(name string, d DialogueData) (*InspectionDocument, error)
	// WriteDialogueFor also writes the owner's trigger, whose planned action
	// starts the dialogue, in the same edit.
	WriteDialogueFor(owner InspectionMessageOwner, name string, d DialogueData) (*InspectionDocument, error)
	RemoveDialogue(name string) (*InspectionDocument, error)
	// DialogueUsers are the triggers that start the dialogue, in trigger
	// order, each with its actions that start it.
	DialogueUsers(name string) []DialogueUser
	// DialogueIssues are the file checks of d, each as a plain phrase.
	DialogueIssues(d DialogueData) []DialogueIssue
	// FreeMark is a script variable no node and no dialogue uses, -1 for none.
	FreeMark(d DialogueData) int
	// DialogueVoices are the install paths of the sounds a page may speak:
	// the open mod's WAV files, sorted; none with no mod open.
	DialogueVoices() []string
	// ImportVoice imports the host file source as a sound of the open mod's
	// files under sfx/voice, answering its install path; the import is one
	// step of the mod, as the Files page's import is.
	ImportVoice(source string) (string, *InspectionDocument, error)
}

// DialogueRef names a dialogue file: Folder is the folder of the open mod
// that holds it, "" for the open map's own, and Name its name.
type DialogueRef struct{ Folder, Name string }

// DialogueTalkReply is what a reply of a talk in town holds beside its words
// and its next page: whether it takes the mission of the talk's row, and its
// conditions and its changes to the mod's globals as the file's lists.
type DialogueTalkReply struct {
	Take      bool
	When, Set string
}

// InspectionTalkReplies is a dialogue host whose replies are a town talk's:
// TalkReplyFields are the fields of t and SetTalkReply is t with field key
// set to value. The field that names a list entry has a key ending in a
// number and a word; the same number with TalkReplyRemove takes it out.
type InspectionTalkReplies interface {
	TalkReplyFields(t DialogueTalkReply) []InspectionField
	SetTalkReply(t DialogueTalkReply, key, value string) (DialogueTalkReply, error)
}

// TalkReplyRemove is the word of a talk reply's key that removes an entry.
const TalkReplyRemove = "remove"

// InspectionDialogueFolders is a host that also keeps dialogue files in a
// folder of the open mod other than the map's: DialogueFolder is the
// dialogue host of folder, false when it keeps none there.
type InspectionDialogueFolders interface {
	DialogueFolder(folder string) (InspectionDialogues, bool)
}

// DialogueUser is a trigger that starts a dialogue: its label (its name, else
// #n), its index, and the node ids of its actions that start the dialogue.
type DialogueUser struct {
	Trigger string   `json:"trigger"`
	Index   int      `json:"index"`
	Actions []uint32 `json:"actions"`
}

// String is the trigger's label and its starting actions, as "Mill (#5)".
func (u DialogueUser) String() string {
	ids := make([]string, len(u.Actions))
	for i, id := range u.Actions {
		ids[i] = "#" + strconv.FormatUint(uint64(id), 10)
	}
	return u.Trigger + " (" + strings.Join(ids, ", ") + ")"
}

// DialogueUsersText is users as one phrase, "Mill (#5), Gate (#7)".
func DialogueUsersText(users []DialogueUser) string {
	out := make([]string, len(users))
	for i, u := range users {
		out[i] = u.String()
	}
	return strings.Join(out, ", ")
}

// validDialogueName reports that name can name a dialogue file: one to 32
// lower-case letters, digits or underscores.
func validDialogueName(name string) bool {
	if name == "" || len(name) > 32 {
		return false
	}
	for _, c := range name {
		if c != '_' && (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// DialogueIssue is one broken check: Rule is the check's word key, Node the
// node's name, Reply its reply number from 1 (0 for the node), Other the
// next node's or variable's number.
type DialogueIssue struct {
	Rule  string
	Node  string
	Reply int
	Other int
}

// DialogueData is a dialogue as the host reads and writes it: nodes in file
// order, the first node starting.
type DialogueData struct {
	Nodes []DialogueNodeData
}

// DialogueNodeData is one node: its id, its name, its text by language code
// and its replies (at most four).
type DialogueNodeData struct {
	ID   int
	Name string
	Text map[string]string
	// Speaks says Speaker is the speaker record the page shows; Variants are
	// the page's texts by hero variant key, each by language; Next is where a
	// page with no replies goes on (0 ends).
	Speaks   bool
	Speaker  int
	Variants map[string]map[string]string
	Next     int
	Replies  []DialogueReplyData
	// Voice is the install path of the sound the page speaks, "" for none.
	Voice string
}

// DialogueReplyData is one reply: its texts, the node it leads to (0 ends
// the dialogue), the once mark (0 for a reply that is not once, then Once is
// false), hidden or disabled, and its condition and outcome as the nodes
// the trigger wizard writes: Keep names a node as it stands.
type DialogueReplyData struct {
	Text     map[string]string
	Next     int
	Once     bool
	Mark     int
	Disabled bool
	Pairs    []WizardPair
	Actions  []WizardNode
	// Talk is a town talk's part, zero in a map's dialogue.
	Talk DialogueTalkReply
}
