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
	size := speakerPictureSize()
	held := assetPNG(t, size.X, size.Y, color.RGBA{B: 200, A: 255})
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
		args: map[string]any{"at": "mod/missions", "from_mod": other, "to_mod": "ambush", "maps": []string{"maps/ford.alm"}}}
	c.tool = func(name string, args any) string { return toolError(t, tool(name, args)) }
	return c, func(name string, args any) { must(name, args) }
}

func (c copyPicturesCase) file(rel string) []byte { return c.host.workspace.Project.Files[rel] }

func TestCopyModMapsReplacesAHeldSpeakerPictureOnlyWhenAsked(t *testing.T) {
	c, must := newCopyPictures(t, false)
	want := strings.SplitN(words.For("").Text("editor.asset.replace"), "%s", 2)[0]
	if text := c.tool("copy", c.args); !strings.Contains(text, want) || !strings.Contains(text, c.pic) {
		t.Fatalf("the copy without replace says %q, want the import's words %q", text, want)
	}
	if !bytes.Equal(c.file(c.pic), c.old) || c.file(mod.SpeakersFile) != nil {
		t.Fatal("a refused copy changed the project")
	}
	c.args["replace"] = true
	must("copy", c.args)
	if !bytes.Equal(c.file(c.pic), c.new) || c.file(mod.SpeakersFile) == nil {
		t.Fatal("the copy with replace did not replace the picture and add the record")
	}
	must("undo", map[string]any{})
	if !bytes.Equal(c.file(c.pic), c.old) || c.file(mod.SpeakersFile) != nil {
		t.Fatal("one undo did not take the whole copy back")
	}
}

func TestCopyModMapsKeepsAHeldSpeakerPictureOfTheSameBytes(t *testing.T) {
	c, must := newCopyPictures(t, true)
	must("copy", c.args)
	if !bytes.Equal(c.file(c.pic), c.new) || c.file(mod.SpeakersFile) == nil {
		t.Fatal("the copy did not add the record over the same picture")
	}
}

func TestCopyModMapsChecksExistingPortraitAndAddsMessageSpeaker(t *testing.T) {
	c, must := newCopyPictures(t, false)
	other := c.args["from_mod"].(string)
	ann := fmt.Sprintf("[[speaker]]\nid=20000\nname='Ann'\npicture='%s'\n", c.pic)
	pic := speakerPictureFile(20001)
	bob := fmt.Sprintf("[[speaker]]\nid=20001\nname='Bob'\npicture='%s'\n", pic)
	before := workspaceBytes(c.host.workspace)
	writeTestPlayInput(t, filepath.Join(other, mod.SpeakersFile), []byte("[["))
	if text := c.tool("copy", c.args); !strings.Contains(text, mod.SpeakersFile) {
		t.Fatalf("the refusal omits the unreadable speaker table: %q", text)
	}
	if !bytes.Equal(before, workspaceBytes(c.host.workspace)) {
		t.Fatal("a broken source speaker table left a partial copy")
	}
	writeTestPlayInput(t, filepath.Join(other, mod.SpeakersFile), []byte(ann+bob))
	face := speakerPNG(t, filepath.Join(other, pic), color.RGBA{G: 200, A: 255})
	writeTestPlayInput(t, filepath.Join(other, "maps", "ford.dialogs", "hello.toml"), []byte("[[node]]\nid=1\nen='Hi'\nspeaker=20000\n"))
	writeTestPlayInput(t, filepath.Join(other, "maps", "ford.text", "event01.txt"), []byte("<part=1 npc=20001>Hello"))
	const broken = "maps/ford.dialogs/broken.toml"
	writeTestPlayInput(t, filepath.Join(other, broken), []byte("[["))
	c.host.workspace.Project.Files[mod.SpeakersFile] = []byte(ann)
	if text := c.tool("copy", c.args); !strings.Contains(text, c.pic) {
		t.Fatalf("the refusal omits the conflicting portrait: %q", text)
	}
	if !bytes.Equal(c.file(c.pic), c.old) || string(c.file(mod.SpeakersFile)) != ann || c.file(pic) != nil {
		t.Fatal("the refused copy changed the speakers")
	}
	c.args["replace"] = true
	must("copy", c.args)
	if note := c.host.SaveNote(); !strings.Contains(note, broken) {
		t.Fatalf("unreadable dialogue omitted from copy note: %s", note)
	}
	d, err := mod.ParseSpeakers("ambush", mod.SpeakersFile, c.file(mod.SpeakersFile))
	if err != nil || len(d.Speakers) != 2 || d.Speakers[1].ID != 20001 || d.Speakers[1].Picture != pic {
		t.Fatalf("the copied speakers: %+v, %v", d.Speakers, err)
	}
	if !bytes.Equal(c.file(c.pic), c.new) || !bytes.Equal(c.file(pic), face) {
		t.Fatal("the dialogue and message did not bring both portraits")
	}
}
