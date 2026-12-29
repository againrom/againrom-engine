package game

import (
	"cmp"
	"errors"
	"path/filepath"
	"sync"

	"againrom/pkg/hostfile"
)

// optionsWriter is the one road to an options file. A key's change waits here
// and is written off the frame, all waiting changes in one write; a read or a
// write in place comes after them.
type optionsWriter struct {
	queue *autosaveQueue
	// disk is held for one read, or for one read-modify-write.
	disk sync.Mutex

	mu      sync.Mutex
	waiting []optionsChange // changes no write has taken yet
}

type optionsChange = func(m map[string]string) error

// optionsWriters holds the writer of each path, so every copy of a store and
// every store made anew for the same file reach the same one.
var optionsWriters sync.Map

func (s OptionsStore) writer() *optionsWriter {
	path := filepath.Clean(s.Path)
	w, ok := optionsWriters.Load(path)
	if !ok {
		w, _ = optionsWriters.LoadOrStore(path, &optionsWriter{queue: newAutosaveQueue()})
	}
	return w.(*optionsWriter)
}

// fromKey is the store as a key or a step of the sound page uses it. With a
// window, a change made through it returns at once, and outcomes tells how its
// write ended.
func (s OptionsStore) fromKey() OptionsStore {
	s.late = s.inline != nil
	return s
}

// settle waits until every change made so far is written or refused.
func (s OptionsStore) settle() {
	if s.Path != "" {
		s.writer().queue.wait()
	}
}

// outcomes returns and clears how the writes of keys ended, oldest first; nil
// is a kept write.
func (s OptionsStore) outcomes() []error {
	if s.Path == "" {
		return nil
	}
	var out []error
	for _, r := range s.writer().queue.take(false) {
		out = append(out, r.err)
	}
	return out
}

// later leaves change to the writer. The first change that waits queues the
// write; the ones after it, until that write begins, go with it.
func (w *optionsWriter) later(s OptionsStore, change optionsChange) {
	w.mu.Lock()
	w.waiting = append(w.waiting, change)
	first := len(w.waiting) == 1
	w.mu.Unlock()
	if !first {
		return
	}
	w.queue.submit(s.inline(), false, "", func() autosaveResult {
		w.mu.Lock()
		changes := w.waiting
		w.waiting = nil
		w.mu.Unlock()
		return autosaveResult{err: w.write(s, changes...)}
	})
}

// write reads the file, applies changes in order and writes it once.
func (w *optionsWriter) write(s OptionsStore, changes ...optionsChange) error {
	w.disk.Lock()
	defer w.disk.Unlock()
	was, lookErr := hostfile.Look(s.Path)
	m, err := s.readFile()
	if err = cmp.Or(err, lookErr); err != nil {
		return err
	}
	changed := false
	for _, change := range changes {
		err := change(m)
		if errors.Is(err, errOptionsUnchanged) {
			continue
		}
		if err != nil {
			return err
		}
		changed = true
	}
	if !changed {
		return nil
	}
	err = s.writeAll(m, was)
	if errors.Is(err, hostfile.ErrChanged) {
		return errors.New(s.words.Text("options.changed"))
	}
	return err
}
