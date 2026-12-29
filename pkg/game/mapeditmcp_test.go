package game

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"againrom/internal/witness"
	"againrom/pkg/editormcp"
	"againrom/pkg/ui"
)

// editorMCP serves e over an in-process pipe, running e's Update and frame
// completion while a call waits, and answers a tool caller and one that
// fails the test on a tool error. The pipe closes with the test.
func editorMCP(t *testing.T, e *ui.MapEditor) (tool, must func(name string, args any) editormcp.Result) {
	t.Helper()
	tool, must, _ = editorMCPClient(t, e, image.Point{})
	return tool, must
}

func editorMCPClient(t *testing.T, e *ui.MapEditor, size image.Point) (tool, must func(string, any) editormcp.Result, finish func() string) {
	t.Helper()
	server := e.EnableMCP(0)
	inRead, inWrite := io.Pipe()
	outRead, outWrite := io.Pipe()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(ctx, inRead, outWrite) }()
	var diagnostic bytes.Buffer
	var loopErr error
	var step chan struct{}
	loopDone := make(chan struct{})
	windowless := size != (image.Point{})
	if windowless {
		go func() {
			defer close(loopDone)
			loopErr = e.RunWindowless(size.X, size.Y, &diagnostic)
		}()
	} else {
		step = make(chan struct{})
		close(step)
	}
	t.Cleanup(func() {
		e.CloseMCP()
		cancel()
		_ = inWrite.Close()
		_ = inRead.Close()
		_ = outRead.Close()
		_ = outWrite.Close()
		<-serverDone
		if windowless {
			<-loopDone
		}
	})
	finish = func() string {
		t.Helper()
		if err := inWrite.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-loopDone:
			if loopErr != nil {
				t.Fatal(loopErr)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return diagnostic.String()
	}
	scan := bufio.NewReader(outRead)
	id := 0
	call := func(method string, params any) json.RawMessage {
		t.Helper()
		id++
		b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Fprintf(inWrite, "%s\n", b); err != nil {
			t.Fatal(err)
		}
		done := make(chan []byte, 1)
		go func() {
			b, err := scan.ReadBytes('\n')
			if err != nil {
				done <- nil
			} else {
				done <- b
			}
		}()
		for {
			select {
			case b := <-done:
				var rsp struct {
					Result json.RawMessage
					Error  any
				}
				if json.Unmarshal(b, &rsp) != nil || rsp.Error != nil {
					t.Fatalf("RPC failed: %s", b)
				}
				return rsp.Result
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-loopDone:
				t.Fatalf("loop stopped before reply: %v", loopErr)
			case <-step:
				if err := e.Update(); err != nil {
					t.Fatal(err)
				}
				e.CompleteMCPFrame(func() (image.Image, error) { return image.NewRGBA(image.Rect(0, 0, 1280, 800)), nil })
				runtime.Gosched()
			}
		}
	}
	tool = func(name string, args any) editormcp.Result {
		t.Helper()
		var r editormcp.Result
		b := call("tools/call", map[string]any{"name": name, "arguments": args})
		if json.Unmarshal(b, &r) != nil {
			t.Fatal(string(b))
		}
		return r
	}
	must = func(name string, args any) editormcp.Result {
		t.Helper()
		r := tool(name, args)
		if r.IsError {
			t.Fatalf("%s: %+v", name, r)
		}
		return r
	}
	call("initialize", map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "fixture", "version": "1"}})
	if windowless {
		var list struct{ Tools []editormcp.Tool }
		if err := json.Unmarshal(call("tools/list", map[string]any{}), &list); err != nil || len(list.Tools) == 0 {
			t.Fatalf("tools/list: %d tools, %v", len(list.Tools), err)
		}
	}
	return tool, must, finish
}

func TestWindowlessEditorMCPOverPipes(t *testing.T) {
	size := image.Pt(960, 640)
	e := agentEditor(t)
	_, must, finish := editorMCPClient(t, e, size)
	must("add", map[string]any{"at": "map", "width": 32, "height": 32})
	added := commandReport(t, must("add", map[string]any{"at": "Unit", "x": 10, "y": 10, "values": map[string]any{"identity": 1}}))
	var got struct{ Record struct{ ScriptID int } }
	read := must("read", map[string]any{"at": "Unit/0"})
	if err := json.Unmarshal([]byte(read.Content[0].Text), &got); err != nil || got.Record.ScriptID <= 0 || float64(got.Record.ScriptID) != added["script_id"] {
		t.Fatalf("read %v after add %v: %v", got, added, err)
	}
	frame := must("frame", map[string]any{}).Content[0]
	b, err := base64.StdEncoding.DecodeString(frame.Data)
	if err != nil || frame.MimeType != "image/png" {
		t.Fatalf("frame type %q: %v", frame.MimeType, err)
	}
	pic, err := witness.Decode(bytes.NewReader(b))
	if err != nil || pic.Bounds().Size() != size {
		t.Fatalf("expected a %v PNG: %v", size, err)
	}
	path := filepath.Join(t.TempDir(), "built.alm")
	must("save", map[string]any{"path": path})
	if line := finish(); line != "" {
		t.Fatalf("saved map: %s", line)
	}
	if saved, err := os.ReadFile(path); err != nil || !bytes.Equal(saved, savedMap(t, e.Document().SourceBytes)) {
		t.Fatalf("saved map differs: %v", err)
	}

	f, dirty, edits, target := savedWork(t)
	t.Cleanup(edits.inspector.leaveRecovery)
	before := installFiles(t, target)
	_, _, disconnect := editorMCPClient(t, dirty, size)
	line := disconnect()
	if !maps.Equal(before, installFiles(t, target)) {
		t.Fatal("disconnect changed the project files")
	}
	job, err := edits.stageRecovery()
	if err != nil {
		t.Fatal(err)
	}
	folder := job.folder
	if folder == "" || !strings.Contains(line, folder) || strings.Count(line, "\n") != 1 || !edits.Dirty() {
		t.Fatalf("expected one warning naming %q, got %q", folder, line)
	}
	holdsWork(t, f, folder, mustSaveBytes(t, edits))
}

func TestMapEditorMCPKeepsRealModelHistoryAndSavedBytes(t *testing.T) {
	original := inspectionFixtureBytes(t)
	_, e, source := openTestMapEditor(t, original)
	tool, must := editorMCP(t, e)
	cell := must("open", map[string]any{"at": "map", "x": 11, "y": 12})
	var from struct{ X, Y int }
	if json.Unmarshal([]byte(cell.Content[0].Text), &from) != nil {
		t.Fatal(cell)
	}
	must("pointer", map[string]any{"action": "click", "x": from.X, "y": from.Y})
	if e.Selected() != 0 {
		t.Fatalf("selected %d", e.Selected())
	}
	to := e.CellPoint(image.Pt(13, 14))
	if _, shown := e.PopupRect(); shown {
		t.Fatal("single click opened a popup")
	}
	must("pointer", map[string]any{"action": "double_click", "x": from.X, "y": from.Y})
	if _, shown := e.PopupRect(); !shown {
		t.Fatal("double click did not open a popup")
	}
	// Clear the cells before dragging.
	clearPopup(e, image.Pt(from.X, from.Y), to)
	must("pointer", map[string]any{"action": "drag", "x": from.X, "y": from.Y, "to_x": to.X, "to_y": to.Y})
	if !e.Dirty() || !e.Document().Edits.CanUndo() {
		t.Fatal("real model has no history")
	}
	checkMovedMapBytes(t, original, e.Document().SourceBytes, 0, image.Pt(13, 14))
	changed := bytes.Clone(e.Document().SourceBytes)
	must("key", map[string]string{"name": "undo"})
	if e.Dirty() || !bytes.Equal(original, e.Document().SourceBytes) {
		t.Fatal("undo did not restore exact ALM bytes")
	}
	must("key", map[string]string{"name": "redo"})
	if !e.Dirty() || !bytes.Equal(changed, e.Document().SourceBytes) {
		t.Fatal("redo did not restore edit")
	}
	must("open", map[string]string{"path": source})
	if !e.Dirty() || !bytes.Equal(changed, e.Document().SourceBytes) {
		t.Fatal("dirty Open discarded work")
	}
	must("key", map[string]string{"name": "escape"})
	must("read", map[string]any{"at": "map", "x": 13, "y": 14})
	if result := tool("save", map[string]any{"path": source}); result.IsError {
		t.Fatalf("Save As over the map's own file: %+v", result)
	}
	if got, err := os.ReadFile(source); err != nil || !bytes.Equal(got, savedMap(t, changed)) {
		t.Fatal("Save As over the map's own file did not write it", err)
	}
	if e.Dirty() {
		t.Fatal("Save As over the map's own file did not checkpoint history")
	}
	must("key", map[string]string{"name": "escape"})
	target := filepath.Join(t.TempDir(), "copy.alm")
	must("save", map[string]any{"path": target})
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, savedMap(t, changed)) {
		t.Fatal("Save As output differs from model", err)
	}
	if e.Dirty() {
		t.Fatal("Save As did not checkpoint history")
	}
	must("frame", map[string]any{})
}

// atMission and atHandout are the addresses of a mission and a hand-out.
func atMission(key string) string {
	return "mod/missions/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(key)
}

func atHandout(pick string) string {
	return "mod/handout/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(pick)
}
