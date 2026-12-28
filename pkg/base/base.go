// Package base names the game installs the engine can run on and states what
// each one is missing.
//
// A base is a directory of the original game's archives. A Profile describes one
// known base: the files it ships, the digest of its main archive, and the limits
// the engine has on it. Detect reads the directory (read-only) and returns the
// profile it matches, or an error that says why no profile fits.
//
// Of this repository the package imports the install name resolver, the archive
// index reader and the row tables. Beyond names it reads the size and SHA-256
// digest of the main archive and the index of an archive a game's marks name.
// The digests are constants: a hash is not an install byte.
package base

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"againrom/pkg/installpath"
)

// Profile identifiers. Mods name a base by these ids in applies-to.
const (
	ROM1EN   = "rom1-en"
	ROM1RU   = "rom1-ru"
	ROM1Demo = "rom1-demo"

	ROM2EN = "rom2-en"
	ROM2RU = "rom2-ru"

	// ROM1 is the id of a root that holds the five archives and matches no
	// known build and no known language.
	ROM1 = "rom1"

	// ROM2 is that id for a root that carries the second game's files.
	ROM2 = "rom2"
)

// Game names the game a root belongs to. A root's game is read from its
// archives, and the empty value of Profile.Game means the default game, the first
// row of the game table.
type Game string

const (
	GameROM1 Game = "rom1"
	GameROM2 Game = "rom2"
)

// MainArchive is the file whose size and digest identify a build.
const MainArchive = "main.res"

// DefaultFirstMission is the campaign mission a new game opens on a base whose
// profile names none.
const DefaultFirstMission = 10

// Build is one known copy of the main archive.
type Build struct {
	Size   int64
	SHA256 string
}

// Limits state what the engine cannot do on a base, as the profile's author
// observed it. The zero value is "no limit".
type Limits struct {
	// NoCharacterGeneration: the base ships no character generation art, so a
	// new game opens FirstMission with the engine's default party and shows no
	// generation screen.
	NoCharacterGeneration bool

	// FirstMission is the mission a new game opens; zero means
	// DefaultFirstMission.
	FirstMission int

	// HeroStats are the Body, Reaction, Mind and Spirit of the hero such a new
	// game opens with; zeros mean the engine's default hero.
	HeroStats [4]int32

	// Notes are the other stated limits, one sentence each.
	Notes []string
}

// Profile describes one known base.
type Profile struct {
	ID    string
	Title string

	// Game is the game the profile belongs to; empty means the default game.
	Game Game

	// Language is the language entry of the base's main archive: "english",
	// "russian", or empty when the profile does not state one.
	Language string

	// Files are the names, beside the five required archives, that a base of
	// this profile ships. Names compare case-insensitively.
	Files []string

	// Builds are the known main archives. A profile with no build is matched by
	// language only.
	Builds []Build

	Limits Limits

	// StraightCone is the build's straight Acid Stream x offsets per pulse; a
	// nil row is the symmetric wedge.
	StraightCone [5][]int32

	// OutpostSpread: the type-10 pass keeps the members' spread as an
	// Outpost's radius (R2-ENGINE-511).
	OutpostSpread bool

	// HeroBodyRaise: the corpse walk raises a body of class word 0x21..0x24
	// below -61 health to -61 (R2-ENGINE-1825).
	HeroBodyRaise    bool
	AppendAreaTarget bool

	// InnOwnerGroups: the Inn's group-kill offers skip the Inn owner's
	// groups (R2-ENGINE-537, R2-ENGINE-3902).
	InnOwnerGroups bool

	// InnPotionOwnStats: the Inn offers a stat potion by the hero's stats
	// without what he wears (R2-ENGINE-4465).
	InnPotionOwnStats bool

	// InnEscortStepHandover: the arrival check hands the escort to the
	// destination Inn's owner on every step while it stays within the
	// radius (R2-ENGINE-4531).
	InnEscortStepHandover bool

	// InnEscortLateDeath: an escort's death fails a finished escort quest
	// that is not paid yet (R2-ENGINE-5137).
	InnEscortLateDeath bool

	// InnSkillUnfloored: the skill word is the trained base plus the signed
	// modifier with no floor at zero (R2-ENGINE-3053, R2-ENGINE-3113).
	InnSkillUnfloored bool

	// InnEnchantOvershoot: the Inn's enchant step gives the whole cap below
	// the maximum and skips a piece at or above it (R2-ENGINE-4234).
	InnEnchantOvershoot bool

	// InnEnchantMark: the Russian Inn enchant step marks its worn candidates
	// and keeps the copy only when the displaced piece carries the mark
	// (R2-ENGINE-3891).
	InnEnchantMark bool
	// QuietTableClear suppresses per-item sounds on Undo and Exit (R2-ENGINE-6084, R2-ENGINE-6088).
	QuietTableClear bool
	// BookCastUsesTown keeps a usable building under the book cursor (R2-ENGINE-606).
	BookCastUsesTown bool

	// DeathSackCap: a death bag merges nothing into a cell's sack of this
	// many entries or more; 0 is no bound (R2-ENGINE-1828).
	DeathSackCap int

	// QuietSessionBlows: see BuildRules (R2-ENGINE-4426).
	QuietSessionBlows bool

	// SessionBless: the Russian server's deathmatch and teamplay Bless
	// multiplier and zero chance (R2-ENGINE-4263, R2-ENGINE-4264).
	SessionBless bool

	// SessionFixedDiplomacy, SessionSackEighth, SessionPickupActs: see
	// BuildRules (R2-ENGINE-4488, R2-ENGINE-4447, R2-ENGINE-4566).
	SessionFixedDiplomacy, SessionSackEighth, SessionPickupActs bool

	// SessionRounds: a network session announces the end of its map's time and
	// ends arena rounds by time, as the Russian server and client do
	// (R2-ENGINE-4582, R2-ENGINE-4583, R2-ENGINE-5617).
	SessionRounds bool

	// SpeedModifierKept: an effect leaves a signed modifier speed above 24, as
	// the Russian effect apply does (R2-ENGINE-949).
	SpeedModifierKept bool

	// SessionNoSkillAward: deathmatch, teamplay and arena sessions pay no skill
	// experience, as the Russian server does (R2-ENGINE-4262).
	SessionNoSkillAward bool

	// CharacterFileLimit is the longest character file a map entry takes, 0
	// for the engine's own bound (R2-SESSION-775).
	CharacterFileLimit int

	// RenameLimit is how many characters of a name typed on the character page
	// are kept, 0 for no cut (R2-ENGINE-6140).
	RenameLimit int

	// PoolUnitOnly: Summon and Control Spirit reuse only a plain Unit's body
	// and pass over a Human or Humanoid body (R2-ENGINE-7142).
	PoolUnitOnly bool
}

// GameOf is the profile's game.
func (p Profile) GameOf() Game { return p.Game.Normal() }

// Mission is the mission a new game opens on this profile.
func (p Profile) Mission() int {
	if p.Limits.FirstMission > 0 {
		return p.Limits.FirstMission
	}
	return DefaultFirstMission
}

// Known reports whether p names a profile; the zero Profile does not and states
// no limit.
func (p Profile) Known() bool { return p.ID != "" }

// RequiredArchives are the five archives every base holds, in the order the
// engine opens them.
func RequiredArchives() []string {
	return []string{"main.res", "graphics.res", "scenario.res", "world.res", "movies.res"}
}

// Profiles are the known bases, in the order Detect tries them. The release
// profiles come first only for their digests; the demo is told apart from them
// by its digest and its own extra file.
var Profiles = []Profile{
	{
		ID:       ROM1Demo,
		Title:    "Rage of Mages demo 1.01",
		Language: "english",
		Files:    []string{"video4.res"},
		Builds:   []Build{{Size: 4822928, SHA256: "3601698a93d694d1482ad9af5a6bffd832848e647b9c296a0f013604d955ad2d"}},
		Limits: Limits{
			NoCharacterGeneration: true,
			FirstMission:          41,
			HeroStats:             [4]int32{40, 36, 25, 17}, // MENU-486
			Notes: []string{
				"ships missions 41, 51 and 91 only; the campaign registry declares the full set",
				"ships no character generation, document or training art",
			},
		},
	},
	{
		ID:       ROM1EN,
		Title:    "Rage of Mages, English",
		Language: "english",
		Builds:   []Build{{Size: 5938096, SHA256: "c67fd7585503c9239a160493dbe5622a1b5d93afd60a5fcb0b39b4997507861b"}},
	},
	{
		ID:       ROM1RU,
		Title:    "Rage of Mages, Russian",
		Language: "russian",
		Builds:   []Build{{Size: 4922540, SHA256: "be9199163c2331a74091415d60fd54b833f2be6275ecc35c9b0079aacaa95c40"}},
	},
	{
		ID:       ROM2EN,
		Title:    "Rage of Mages II, English",
		Game:     GameROM2,
		Language: "english",
		Builds:   []Build{{Size: 6619459, SHA256: "27b841ab71e6132eff7acc4fb75a6a2294260c0696b93ceec7f96773fae2d857"}},
		Limits:   rom2Limits,
		// R2-ENGINE-797: pulse 2 repeats -1 and omits -2.
		StraightCone: [5][]int32{2: {-1, -1, 0, 1, 2}},
		// R2-ENGINE-4234: the English Inn enchant step passes the maximum.
		InnEnchantOvershoot: true,
		BookCastUsesTown:    true,
		// R2-ENGINE-4531: the arrival check hands the escort over on each step.
		InnEscortStepHandover: true,
		InnEscortLateDeath:    true,
		// R2-ENGINE-3053: the Inn's skill word keeps a negative value.
		InnSkillUnfloored: true,
		// R2-ENGINE-3041: the English merge refuses at 1024 too.
		DeathSackCap: 1024,
	},
	{
		ID:       ROM2RU,
		Title:    "Rage of Mages II, Russian",
		Game:     GameROM2,
		Language: "russian",
		Builds:   []Build{{Size: 6416437, SHA256: "d51b031c9fbc09d2b15bca837c615619d7987fa09f6daa3c2ef248b86cb4c3e2"}},
		Limits:   rom2Limits,
		// R2-ENGINE-511: the Russian group function stores the spread.
		OutpostSpread: true,
		// R2-ENGINE-1825: the Russian corpse walk raises a hero body to -61.
		HeroBodyRaise:    true,
		AppendAreaTarget: true,
		// R2-ENGINE-537: the Russian block 3 compares the group's owner with the Inn's.
		InnOwnerGroups: true,
		// R2-ENGINE-4465: the Russian potion gate takes the modifier off the stat.
		InnPotionOwnStats: true,
		// R2-ENGINE-4531: the arrival check hands the escort over on each step.
		InnEscortStepHandover: true,
		// R2-ENGINE-3053, R2-ENGINE-3113: the skill word keeps a negative value.
		InnSkillUnfloored: true,
		// R2-ENGINE-3891: the Russian enchant take keeps the copy only for a
		// displaced marked piece.
		InnEnchantMark:  true,
		QuietTableClear: true,
		// R2-ENGINE-1828: the Russian sack merge refuses a bag at 1024 entries.
		DeathSackCap: 1024,
		// R2-ENGINE-7142: the Russian reuse pool passes over Human and Humanoid bodies.
		PoolUnitOnly:      true,
		QuietSessionBlows: true,
		SessionBless:      true,
		// The Russian dedicated server's rules, as the bless above.
		SessionFixedDiplomacy: true,
		SessionSackEighth:     true,
		SessionPickupActs:     true,
		SessionRounds:         true,
		CharacterFileLimit:    0xffff,
		RenameLimit:           11,
		SpeedModifierKept:     true,
		SessionNoSkillAward:   true,
	},
}

var rom2Limits = Limits{FirstMission: 10}

// unrecognised is the profile of a root that holds the five archives and
// matches nothing known by language.
var unrecognised = Profile{ID: ROM1, Title: "Rage of Mages, unrecognised build"}

// Undetected is the profile of an install neither its build nor its language
// identifies: the default game's unrecognised build, so a mod that applies to
// the first game's family, as every shipped mod does, still loads on it.
func Undetected() Profile { return games[0].Unrecognised }

var unrecognisedROM2 = Profile{ID: ROM2, Title: "Rage of Mages II, unrecognised build", Game: GameROM2, Limits: rom2Limits}

// Match is the profile a root was detected as.
type Match struct {
	Profile Profile
	// Exact: the main archive's size and digest are a known build of the
	// profile. A profile matched by language alone is not exact.
	Exact bool
	// Digest is the main archive's SHA-256, empty when it was not read.
	Digest string
	// Main is the path of the main archive as the directory spells it.
	Main string
}

// ID is the matched profile's id, empty for the zero Match.
func (m Match) ID() string { return m.Profile.ID }

// String is the one-line statement -check and the starter print.
func (m Match) String() string {
	if !m.Profile.Known() {
		return "no base detected"
	}
	how := "exact build"
	if !m.Exact {
		how = "unrecognised build, matched by language"
		if unrecognisedID(m.Profile.ID) {
			how = "unrecognised build and language"
		}
	}
	return fmt.Sprintf("%s (%s; %s)", m.Profile.ID, m.Profile.Title, how)
}

// NotInstallError is a root that lacks required archives.
type NotInstallError struct {
	Root    string
	Missing []string
}

func (e *NotInstallError) Error() string {
	return fmt.Sprintf("%s is not a game base: missing %s", e.Root, strings.Join(e.Missing, ", "))
}

// PartialError is a root whose main archive is a known build but which lacks a
// file the profile ships.
type PartialError struct {
	Root    string
	Profile string
	Missing []string
}

func (e *PartialError) Error() string {
	return fmt.Sprintf("%s holds the main archive of %s but is missing %s", e.Root, e.Profile, strings.Join(e.Missing, ", "))
}

// MismatchError is a requested profile that differs from the detected one.
type MismatchError struct {
	Want string
	Got  Match
}

func (e *MismatchError) Error() string {
	return fmt.Sprintf("base %s was requested but the root is %s", e.Want, e.Got)
}

// Require reports an error unless m is the profile id want. An empty want
// accepts any base.
func Require(want string, m Match) error {
	if want == "" || m.Profile.ID == want {
		return nil
	}
	return &MismatchError{Want: want, Got: m}
}

// Find returns the known profile with id.
func Find(id string) (Profile, bool) {
	for _, p := range Profiles {
		if p.ID == id {
			return p, true
		}
	}
	for _, r := range games {
		if r.Unrecognised.ID == id {
			return r.Unrecognised, true
		}
	}
	return Profile{}, false
}

// Nameable reports whether a -base flag may name id: a profile Find knows,
// except the default game's unrecognised build, which pins no base.
func Nameable(id string) bool {
	_, ok := Find(id)
	return ok && id != Undetected().ID
}

// IDs lists the profile ids a -base flag accepts.
func IDs() []string {
	ids := make([]string, 0, len(Profiles))
	for _, p := range Profiles {
		ids = append(ids, p.ID)
	}
	return ids
}

// Language reads the language entry of the main archive at path: "english",
// "russian", or "" when it cannot be read. It is supplied by the caller because
// reading an archive is not this package's business.
type Language func(mainArchive string) string

// Detect matches root against the known profiles. It lists the directory, stats
// the main archive and, only when its size equals a known build's, reads it once
// to take its SHA-256. It never writes.
//
// The language function is asked only when no digest matches; a nil one is the
// same as an unreadable archive.
func Detect(root string, language Language) (Match, error) {
	return DetectIn(root, Profiles, language)
}

// DetectIn is Detect over the given profiles.
func DetectIn(root string, profiles []Profile, language Language) (Match, error) {
	return detect(installpath.New(root), root, profiles, language)
}

// detect is DetectIn over files, the resolver of root; every name is looked
// up, stated and read through it.
func detect(files *installpath.Resolver, root string, profiles []Profile, language Language) (Match, error) {
	// present reports whether a file stands under root by name, whatever the
	// case of its name; two names differing only by case are an error.
	present := func(name string) (bool, error) {
		e, err := files.Resolve(name)
		if errors.Is(err, installpath.ErrAmbiguous) {
			return false, err
		}
		return err == nil && !e.Dir, nil
	}
	var missing []string
	for _, name := range ArchivesIn(files) {
		ok, err := present(name)
		if err != nil {
			return Match{}, err
		}
		if !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return Match{}, &NotInstallError{Root: root, Missing: missing}
	}
	marked, read, err := markedGame(files)
	if err != nil {
		return Match{}, err
	}
	mainPath, err := files.Path(MainArchive)
	if err != nil {
		return Match{}, err
	}
	known, digest, err := knownBuild(files, profiles)
	if err != nil {
		return Match{}, fmt.Errorf("%s: %w", mainPath, err)
	}
	if known != nil {
		// A known build settles the game.
		if own := known.GameOf().row(); read && own.Game != marked.Game {
			return Match{}, &MixedError{Root: root, Main: own.title(), Rest: marked.title()}
		}
		var absent []string
		for _, f := range known.Files {
			ok, err := present(f)
			if err != nil {
				return Match{}, err
			}
			if !ok {
				absent = append(absent, f)
			}
		}
		if len(absent) > 0 {
			return Match{}, &PartialError{Root: root, Profile: known.ID, Missing: absent}
		}
		return Match{Profile: *known, Exact: true, Digest: digest, Main: mainPath}, nil
	}
	var lang string
	if language != nil {
		lang = language(mainPath)
	}
	for _, p := range inGame(profiles, marked.Game) {
		if len(p.Files) == 0 && p.Language != "" && p.Language == lang {
			return Match{Profile: p, Digest: digest, Main: mainPath}, nil
		}
	}
	return Match{Profile: marked.Unrecognised, Digest: digest, Main: mainPath}, nil
}

// knownBuild is the profile the main archive is a known build of, nil when it
// is none, and the digest, empty when no build has the archive's size.
func knownBuild(files *installpath.Resolver, profiles []Profile) (*Profile, string, error) {
	st, err := files.Stat(MainArchive)
	if err != nil {
		return nil, "", err
	}
	var digest string
	for i := range profiles {
		for _, b := range profiles[i].Builds {
			if b.Size != st.Size() {
				continue
			}
			if digest == "" {
				if digest, err = fileDigest(files, MainArchive); err != nil {
					return nil, "", err
				}
			}
			if digest == b.SHA256 {
				return &profiles[i], digest, nil
			}
		}
	}
	return nil, digest, nil
}

func inGame(profiles []Profile, game Game) []Profile {
	var out []Profile
	for _, p := range profiles {
		if p.GameOf() == game {
			out = append(out, p)
		}
	}
	return out
}

// fileDigest is the SHA-256 of the file rel names, in lower-case hex.
func fileDigest(files *installpath.Resolver, rel string) (string, error) {
	f, err := files.Open(rel)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
