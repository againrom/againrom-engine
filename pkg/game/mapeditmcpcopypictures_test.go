package game

import (
	"bytes"
	"fmt"
	"image/color"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/words"
)

type copyPicturesCase struct {
	host     *mapInspectionEdits
	args     map[string]any
	pic      string
	old, new []byte
	tool     func(string, any) string
}

func newCopyPictures(t *testing.T, same bool) (copyPicturesCase, func(string, any)) {
	t.Helper()
	f, e, spare, _ := makeMapEditor(t, "")
	e.Layout(1920, 1080)
	raw := spare.model.Bytes()
	f.x.archives.Containers.Overlay("scenario/30.alm", func() ([]byte, error) { return raw, nil })
	f.x.missionHeld = nil
	pic := speakerPictureFile(mod.FirstModSpeaker)
	other := writeNamedEditorMod(t, t.TempDir(), "other", "[[mission]]\nkind='replace'\nkey='ford'\nnumber=30\nmap='maps/ford.alm'\n")
	writeTestPlayInput(t, filepath.Join(other, "maps", "ford.alm"), raw)
	writeTestPlayInput(t, filepath.Join(other, "data", "speakers.toml"), []byte(fmt.Sprintf("[[speaker]]\nid=%d\nname='Ann'\npicture='%s'\nmap='maps/ford.alm'\nunit=10\n", mod.FirstModSpeaker, pic)))
	if err := os.MkdirAll(filepath.Join(other, filepath.FromSlash(path.Dir(pic))), 0o755); err != nil {
		t.Fatal(err)
	}
	fresh := speakerPNG(t, filepath.Join(other, filepath.FromSlash(pic)), color.RGBA{R: 200, A: 255})
	held := assetPNG(t, 4, 4, color.RGBA{B: 200, A: 255})
	if same {
		held = fresh
	}
	s := formHost(e)
	if _, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
		if err := w.openProject(s.inspector.mod); err != nil {
			return err
		}
		w.Project.Files[pic] = bytes.Clone(held)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	tool, must := editorMCP(t, e)
	c := copyPicturesCase{host: s, pic: pic, old: held, new: fresh,
		args: map[string]any{"from_mod": other, "to_mod": "ambush", "maps": []string{"maps/ford.alm"}}}
	c.tool = func(name string, args any) string { return toolError(t, tool(name, args)) }
	return c, func(name string, args any) { must(name, args) }
}

func (c copyPicturesCase) file(rel string) []byte { return c.host.workspace.Project.Files[rel] }

func TestCopyModMapsReplacesAHeldSpeakerPictureOnlyWhenAsked(t *testing.T) {
	c, must := newCopyPictures(t, false)
	want := strings.SplitN(words.For("").Text("editor.asset.replace"), "%s", 2)[0]
	if text := c.tool("copy_mod_maps", c.args); !strings.Contains(text, want) || !strings.Contains(text, c.pic) {
		t.Fatalf("copy_mod_maps without replace says %q, want the import's words %q", text, want)
	}
	if !bytes.Equal(c.file(c.pic), c.old) || c.file(mod.SpeakersFile) != nil {
		t.Fatal("a refused copy changed the project")
	}
	c.args["replace"] = true
	must("copy_mod_maps", c.args)
	if !bytes.Equal(c.file(c.pic), c.new) || c.file(mod.SpeakersFile) == nil {
		t.Fatal("copy_mod_maps with replace did not replace the picture and add the record")
	}
	must("undo", map[string]any{})
	if !bytes.Equal(c.file(c.pic), c.old) || c.file(mod.SpeakersFile) != nil {
		t.Fatal("one undo did not take the whole copy back")
	}
}

func TestCopyModMapsKeepsAHeldSpeakerPictureOfTheSameBytes(t *testing.T) {
	c, must := newCopyPictures(t, true)
	must("copy_mod_maps", c.args)
	if !bytes.Equal(c.file(c.pic), c.new) || c.file(mod.SpeakersFile) == nil {
		t.Fatal("the copy did not add the record over the same picture")
	}
}
