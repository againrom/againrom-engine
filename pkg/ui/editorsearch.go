package ui

// editorSearchText is value as UTF-8: text the editor keeps as UTF-8 stays,
// and installed font bytes the game tier hands over are decoded.
func (e *MapEditor) editorSearchText(value string) string {
	return e.hostUTF8(value)
}
