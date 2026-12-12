package ui

import (
	"errors"
	"image"
	"strconv"
	"strings"
)

// InspectionStock makes the stock of the record at owner, the kind whose Stock
// names the stock's kind; the host refuses an owner its format gives none.
type InspectionStock interface {
	AddStock(owner RecordRef) (*InspectionDocument, error)
	// StockWords are the word ids of the prompt that asks for a stock owner
	// and of the message after a stock is made, as the format's row gives them.
	StockWords() (selectOwner, created string)
}

type InspectionRecords interface {
	AddItemRecipe(kind RecordKind, index int, item int64) (*InspectionDocument, error)
}

type InspectionRecordChoices interface {
	RecordChoices(kind RecordKind, index int, key string) []InspectionChoice
}

// recipeItemField is the item recipe prompt's one field: the selected sack's
// items by their place in it, each with the picture its item field's item
// shows, so the prompt shows them as a picture grid.
func (e *MapEditor) recipeItemField() []InspectionField {
	f := InspectionField{Key: "recipeitem", Label: e.plainWord("editor.prompt.recipe")}
	kind, index := e.selectedRecord()
	if host, ok := Seam[InspectionRecordChoices](e.doc.Edits); ok {
		f.Choices = host.RecordChoices(kind, index, f.Key)
	}
	look, ok := Seam[InspectionItemLook](e.doc.Edits)
	if !ok || len(f.Choices) == 0 || index < 0 {
		return []InspectionField{f}
	}
	codes := map[string]int64{}
	for _, g := range e.doc.Edits.Fields(kind, index) {
		codes[g.Key] = g.Value
	}
	f.Icons = map[int64]*image.RGBA{}
	for _, c := range f.Choices {
		if _, icon := look.ItemLook(codes["item"+strconv.FormatInt(c.Value, 10)]); icon != nil {
			f.Icons[c.Value] = icon
		}
	}
	return []InspectionField{f}
}

func (e *MapEditor) keyRecords(key string) error {
	if !e.editable() || e.catalog {
		return nil
	}
	if key == "structure" {
		e.showRecords(2)
		return nil
	}
	if _, ok := Seam[InspectionRecords](e.doc.Edits); !ok && key != "stock" {
		return nil
	}
	stockHost, ok := Seam[InspectionStock](e.doc.Edits)
	if !ok && key == "stock" {
		return nil
	}
	e.leave(leaveDrag | leavePick | leavePrompt | leaveBrush)
	kind, index := e.selectedRecord()
	if key == "stock" {
		selectWord, createdWord := stockHost.StockWords()
		if kind.Stock() == "" {
			e.message = e.plainWord(selectWord)
			return nil
		}
		// The new stock opens in its window as the unit's sack row opens
		// it: Back returns to the owner.
		back := append(e.objectBack, e.objectPlace())
		old := e.doc
		ch, err := e.commandAddStock(RecordRef{Kind: kind, Index: index})
		if err != nil {
			e.message = err.Error()
			return err
		}
		if ch.doc != nil {
			e.selectNewest(kind.grownStock(old, e.doc))
			e.objectBack = back
			e.message = e.plainWord(createdWord)
		}
		return nil
	}
	if kind != KindStock && kind != KindSack {
		e.message = e.plainWord("editor.recipe.selectsack")
		return nil
	}
	e.openPrompt(editorPrompt{kind: promptItemRecipe})
	return nil
}

func (e *MapEditor) setItemRecipe(text string) error {
	n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		e.message = e.plainWord("editor.recipe.choose")
		return errors.New(e.message)
	}
	kind, index := e.selectedRecord()
	if _, ok := Seam[InspectionRecords](e.doc.Edits); !ok {
		return nil
	}
	ch, err := e.commandAddItemRecipe(itemRecipe{Kind: kind, Index: index, Item: n})
	if err != nil {
		e.message = err.Error()
		return err
	}
	e.leave(leavePrompt)
	if ch.doc != nil {
		e.selectNewest(KindEnchantment)
		e.message = e.plainWord("editor.recipe.created")
	}
	return nil
}
