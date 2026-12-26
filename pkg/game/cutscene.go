package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"againrom/pkg/base"
	"againrom/pkg/hostfile"
	"againrom/pkg/installpath"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
	"againrom/pkg/video"
)

// CutsceneBank selects one optional, disk-indexed video archive. The archive
// choice is explicit: it never searches the process CWD or an unrelated install.
type CutsceneBank struct {
	// root is the install; path the archive file under it and archive the
	// directory its members are addressed under; known is false for a route
	// the edition maps to no archive.
	root, path, archive string
	known               bool
	once                sync.Once
	index               *vfs.FS
	// sizes is the size of each member that can be read; one update.lst names
	// has its loose file's.
	sizes map[string]int64
	err   error
	logos *CutsceneBank
}

// OpenCutscenes is the bank of the install at root over the first game's
// archive of the named speed route, video4 or video8.
func OpenCutscenes(root, archive string) *CutsceneBank {
	return openCutscenes(root, base.Game("").Edition().Cutscenes, archive)
}

// OpenCutscenes is the bank of this install over the archive the profile's
// edition plays the speed route a player asked for, video4 or video8, from.
func (f *FrontEnd) OpenCutscenes(archive string) *CutsceneBank {
	return openCutscenes(f.Archives.Root, f.Base().Profile.Edition().Cutscenes, archive)
}

// openCutscenes is the bank over the archive archives map route to, its
// logos read from the archive of the route that archive names.
func openCutscenes(root string, archives map[string]base.CutsceneArchive, route string) *CutsceneBank {
	a, known := archives[route]
	b := &CutsceneBank{root: root, path: a.Path, archive: a.Name, known: known}
	if logos, ok := archives[a.Logos]; ok {
		b.logos = &CutsceneBank{root: root, path: logos.Path, archive: logos.Name, known: true}
	}
	return b
}

func (b *CutsceneBank) open() error {
	if b == nil {
		return fmt.Errorf("video: no asset root")
	}
	b.once.Do(func() {
		if b.root == "" || !b.known {
			b.err = fmt.Errorf("video: missing root or unknown archive")
			return
		}
		name := installpath.New(b.root).Optional(b.path)
		path, err := cutsceneInstallPath(b.root, strings.Split(name, "/")...)
		if err != nil {
			b.err = err
			return
		}
		// OpenFileIndex validates offsets. This additional video-specific bound
		// prevents an installed node count from requesting a huge index first.
		f, err := os.Open(path)
		if err != nil {
			b.err = err
			return
		}
		var header [24]byte
		_, err = io.ReadFull(f, header[:])
		_ = f.Close()
		if err != nil {
			b.err = err
			return
		}
		if binary.LittleEndian.Uint32(header[20:24]) > 16384 {
			b.err = fmt.Errorf("video: archive registry exceeds 16384 nodes")
			return
		}
		b.index, b.err = vfs.OpenFileBacked([]string{path}, nil)
		if b.err == nil {
			entries := b.index.Entries()
			b.sizes = make(map[string]int64, len(entries))
			for _, e := range entries {
				if _, dup := b.sizes[e.Address]; !dup {
					b.sizes[e.Address] = int64(e.Size)
				}
			}
			for _, line := range followUpdateList(b.index, b.root) {
				address := mod.FoldAddress(line)
				delete(b.sizes, address)
				if file, err := InstallFile(b.root, address); err == nil {
					if info, err := os.Stat(file); err == nil && hostfile.IsFile(info) {
						b.sizes[address] = info.Size()
					}
				}
			}
		}
	})
	return b.err
}

// Media returns exactly the named archive member, from the disk only where
// update.lst names it. It is also the read-only release witness; a missing
// member never falls back to loose files. Logos explicitly use VIDEO4 on both
// speed routes.
func (b *CutsceneBank) Media(name string) ([]byte, error) {
	bank, address, err := b.find(name)
	if err != nil {
		return nil, err
	}
	return bank.index.ReadFile(address)
}

// find is the one lookup of a movie: the bank that holds member name and
// its address there, refused when the name is no member's or the member's
// size is out of range. Media reads what it finds; Films lists it.
func (b *CutsceneBank) find(name string) (*CutsceneBank, string, error) {
	name, err := cutsceneMember(name)
	if err != nil {
		return nil, "", err
	}
	if b != nil && b.logos != nil && strings.HasPrefix(name, "logos/") {
		return b.logos.find(name)
	}
	if err := b.open(); err != nil {
		return nil, "", err
	}
	address := b.archive + "/" + name
	if size, ok := b.sizes[address]; ok {
		if size <= 0 || size > video.MaxMediaBytes {
			return nil, "", fmt.Errorf("video: media size %d outside permitted range", size)
		}
		return b, address, nil
	}
	return nil, "", fmt.Errorf("%w: %s in %s", video.ErrAbsent, name, b.archive)
}

// Films is the movies of directory the bank holds, in the order a play of
// the directory asks for them; none when the bank cannot be read.
func (b *CutsceneBank) Films(directory string) []string {
	var out []string
	for _, name := range ui.NumberedCutscenes(directory) {
		if _, _, err := b.find(name); err == nil {
			out = append(out, name)
		}
	}
	return out
}

// Open decodes the selected member and companion with the portable decoder.
func (b *CutsceneBank) Open(name string) (*video.Player, error) {
	if b == nil {
		return nil, fmt.Errorf("video: no asset root")
	}
	media, err := b.Media(name)
	if err != nil {
		return nil, err
	}
	sidecar, err := b.sidecar(name)
	if err != nil {
		return nil, err
	}
	return video.StartSmackerDecoderWith(media, sidecar)
}

// sidecar reads the registry beside a movie from the same archive (VIDEO-031).
// A movie with no registry plays without effects; a registry that does not
// parse refuses the movie.
func (b *CutsceneBank) sidecar(name string) (*video.Sidecar, error) {
	member, err := cutsceneMember(name)
	if err != nil {
		return nil, err
	}
	bank := b
	if b.logos != nil && strings.HasPrefix(member, "logos/") {
		bank = b.logos
	}
	if err := bank.open(); err != nil {
		return nil, err
	}
	address := bank.archive + "/" + video.SidecarName(member)
	size, ok := bank.sizes[address]
	if !ok {
		return nil, nil
	}
	if size <= 0 || size > maxSidecarBytes {
		return nil, fmt.Errorf("video: sidecar size %d outside permitted range", size)
	}
	data, err := bank.index.ReadFile(address)
	if err != nil {
		return nil, err
	}
	return video.ParseSidecar(data)
}

// maxSidecarBytes bounds an installed registry before it is read.
const maxSidecarBytes = 1 << 20

// CutsceneArchive implements the explicit command-line half of VIDEO-029.
// The legacy machine registry is intentionally not consulted (DIV-508).
func CutsceneArchive(fourX, eightX bool) string {
	if eightX && !fourX {
		return "video8"
	}
	return "video4"
}

func cutsceneMember(name string) (string, error) {
	name = namefold.Archive(strings.ReplaceAll(name, `\`, "/"))
	if len(name) == 0 || len(name) > 240 || !strings.HasSuffix(name, ".smk") || strings.ContainsAny(name, ":\x00") {
		return "", fmt.Errorf("video: invalid member name")
	}
	for _, part := range strings.Split(name, "/") {
		if !namefold.Component(part) {
			return "", fmt.Errorf("video: invalid member path")
		}
	}
	return name, nil
}

// cutsceneInstallPath resolves the components, one path segment each, under
// the selected install whatever the case of their names on disk. The resulting
// absolute DLL path is the only one given to the native helper.
func cutsceneInstallPath(root string, components ...string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("video: no asset root")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	files := installpath.New(abs)
	for i := range components {
		rel := strings.Join(components[:i+1], "/")
		if _, err := files.Resolve(rel); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return "", fmt.Errorf("video: installed %s missing", components[i])
			}
			return "", err
		}
	}
	return files.Path(strings.Join(components, "/"))
}
