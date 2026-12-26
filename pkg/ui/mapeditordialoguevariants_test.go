package ui

import (
	"reflect"
	"testing"
)

type dialogueVariantEdits struct {
	dialogueListEdits
	nodes []DialogueNodeData
}

func (d *dialogueVariantEdits) ReadDialogue(string) (DialogueData, error) {
	return DialogueData{Nodes: d.nodes}, nil
}

func variantDialogueData(t *testing.T, lang string, nodes []DialogueNodeData) DialogueData {
	t.Helper()
	e, _ := speakerPortraitEditor(t, lang)
	e.doc.Edits = &dialogueVariantEdits{dialogueListEdits: dialogueListEdits{speakerPortraitEdits: e.doc.Edits.(*speakerPortraitEdits)}, nodes: nodes}
	if err := e.openDialogue("talk", false, nil); err != nil {
		t.Fatal(err)
	}
	data, err := e.dialogData()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDialogueApplyKeepsOtherLanguageHeroVariants(t *testing.T) {
	node := DialogueNodeData{ID: 1, Name: "n1",
		Text: map[string]string{"en": "Hello"},
		Variants: map[string]map[string]string{
			"woman": {"en": "Hello, lady"},
			"man":   {"en": "Hello, sir"},
		}}
	for _, lang := range []string{"ru", "en"} {
		got := variantDialogueData(t, lang, []DialogueNodeData{node})
		if g := got.Nodes[0]; !reflect.DeepEqual(g.Variants, node.Variants) || g.Text["en"] != "Hello" {
			t.Fatalf("language %s: node written as text %v variants %v", lang, g.Text, g.Variants)
		}
	}
	edited := DialogueNodeData{Variants: map[string]map[string]string{"mage": {"ru": "Маг"}}}
	edited.keepTranslatedVariants(node.Variants, "ru")
	want := map[string]map[string]string{
		"woman_mage": {"en": "Hello, lady", "ru": "Маг"}, "woman_fighter": {"en": "Hello, lady"},
		"man_mage": {"en": "Hello, sir", "ru": "Маг"}, "man_fighter": {"en": "Hello, sir"},
	}
	if !reflect.DeepEqual(edited.Variants, want) {
		t.Fatalf("changed split: %v", edited.Variants)
	}
}

func TestDialogueApplyKeepsPartialVariantBase(t *testing.T) {
	node := DialogueNodeData{ID: 1, Name: "n1",
		Text:     map[string]string{"en": "Hello"},
		Variants: map[string]map[string]string{"woman": {"en": "Hello, lady"}}}
	for _, lang := range []string{"en", "ru"} {
		got := variantDialogueData(t, lang, []DialogueNodeData{node})
		if g := got.Nodes[0]; !reflect.DeepEqual(g.Variants, node.Variants) || !reflect.DeepEqual(g.Text, node.Text) {
			t.Fatalf("language %s: node written as text %v variants %v", lang, g.Text, g.Variants)
		}
	}
}
