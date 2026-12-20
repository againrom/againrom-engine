package sav

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"againrom/pkg/formats/bytecursor"
)

// CampaignRecord is the common campaign mission record written once for the
// main mission and once for each retained child mission
// (SAV-CAMPAIGN-076). All slices are detached from the save bytes.
type CampaignRecord struct {
	Mission         uint32
	MapObject       uint32
	Payment         uint32
	ShopMin         uint32
	ShopMax         uint32
	Announced       bool
	AddHero         []uint16
	EnableMercenary []uint16
	Age             uint32
}

// CampaignDocument is one persisted campaign document pair. Kind 0 is a
// picture and kind 1 is text (SAV-CAMPAIGN-085).
type CampaignDocument struct {
	Value uint32
	Kind  uint32
}

// CampaignMarker is one selected-mission marker-cache record. Picture is its
// NUL-terminated picture name. Value and the final two dwords are typed as
// record fields but deliberately remain unnamed: research establishes their
// wire shape, not their meaning (SAV-CAMPMARK-073).
type CampaignMarker struct {
	Value   uint32
	Picture string
	Field0  uint32
	Field1  uint32
}

// CampaignProjection is the campaign record after the embedded state store.
// It contains only typed fields established by SAV-CAMPAIGN-076..088. The
// +0x114 difficulty word is read through CampaignDifficulty. ScoreEvents preserves the
// +0x128 FAME input; Known distinguishes raw decode from older gob snapshots.
//
// Campaign returns a deep copy, so this value is an immutable projection of a
// File rather than a writable view over its bytes.
type CampaignProjection struct {
	Main                 CampaignRecord
	Children             []CampaignRecord
	MercenaryWorking     []uint16
	MercenaryPristine    []uint16
	MercenaryHired       []bool
	Mercenaries          []uint16
	PermanentMercenaries []uint16
	InnNPC               []uint16
	InnMission           []uint16
	TCMission            []uint16
	ShopMission          []uint16
	Documents            []CampaignDocument
	// Payload is the Againrom-only payload decoded from the carrier pairs of
	// the document list, nil when there are none or they do not decode.
	// PayloadError says why they did not. Documents holds vanilla pairs only.
	Payload      *DocPayload
	PayloadError string
	// CarrierRecords is how many carrier pairs the record held when it was
	// read, decoded or not. Writing ignores it.
	CarrierRecords   int
	SelectedMission  uint32
	AutoGetMission   uint32
	LastMission      uint32
	FirstMapPoint    bool
	MissionTime      uint32
	ScoreEvents      uint32
	ScoreEventsKnown bool
	Markers          []CampaignMarker
}

// Campaign reports the decoded campaign projection. A save whose tail did not
// frame as an embedded state store has no projection. A framed store followed
// by a malformed campaign record returns the parse error without exposing a
// partial value.
func (f *File) Campaign() (CampaignProjection, bool, error) {
	if f == nil || f.store == nil || (f.campaign == nil && f.campaignErr == nil) {
		return CampaignProjection{}, false, nil
	}
	if f.campaignErr != nil {
		return CampaignProjection{}, false, f.campaignErr
	}
	return cloneCampaignProjection(*f.campaign), true, nil
}

// CampaignDifficulty reports the campaign record's +0x114 word, which holds
// the difficulty minus one (SAV-1269). ok and err follow Campaign.
func (f *File) CampaignDifficulty() (word uint32, ok bool, err error) {
	if _, ok, err = f.Campaign(); !ok || err != nil {
		return 0, ok, err
	}
	cc, err := f.campaignTail()
	if err != nil {
		return 0, false, fmt.Errorf("sav: campaign record: %w", err)
	}
	return cc.scalars[1], true, nil
}

// readTail is the one parse of TailRest after the state store. The profile
// names the grammar: the second game's scenario tail, or the first game's
// campaign record, which Campaign, CampaignDifficulty, City, the save
// document and editCampaign all read from this parse.
func (f *File) readTail() {
	if f.profile().scenarioTail {
		f.secondTail, f.secondTailErr = parseSecondTail(f.TailRest)
		return
	}
	f.tail, f.campaign, f.campaignErr = nil, nil, nil
	cc, err := parseCampaignTail(f.TailRest, campaignTailVoice{})
	if err != nil {
		f.campaignErr = err
		return
	}
	campaign := projectCityCampaign(cc)
	f.tail, f.campaign = cc, &campaign
}

// campaignTail is the parsed campaign record of TailRest, shared and not to be
// mutated. A record readTail did not take is parsed in the city wording,
// which also admits a marker picture past maxCampaignElements.
func (f *File) campaignTail() (*cityCampaign, error) {
	if f.tail != nil {
		return f.tail, nil
	}
	return parseCityCampaign(f.TailRest)
}

// scenarioTail is the second game's parsed tail, shared and not to be mutated.
func (f *File) scenarioTail() (*SecondTail, error) {
	if f.secondTail != nil || f.secondTailErr != nil {
		return f.secondTail, f.secondTailErr
	}
	return parseSecondTail(f.TailRest)
}

func cloneCampaignRecord(in CampaignRecord) CampaignRecord {
	out := in
	out.AddHero = append([]uint16(nil), in.AddHero...)
	out.EnableMercenary = append([]uint16(nil), in.EnableMercenary...)
	return out
}

func cloneCampaignProjection(in CampaignProjection) CampaignProjection {
	out := in
	out.Main = cloneCampaignRecord(in.Main)
	out.Children = make([]CampaignRecord, len(in.Children))
	for i := range in.Children {
		out.Children[i] = cloneCampaignRecord(in.Children[i])
	}
	out.MercenaryWorking = append([]uint16(nil), in.MercenaryWorking...)
	out.MercenaryPristine = append([]uint16(nil), in.MercenaryPristine...)
	out.MercenaryHired = append([]bool(nil), in.MercenaryHired...)
	out.Mercenaries = append([]uint16(nil), in.Mercenaries...)
	out.PermanentMercenaries = append([]uint16(nil), in.PermanentMercenaries...)
	out.InnNPC = append([]uint16(nil), in.InnNPC...)
	out.InnMission = append([]uint16(nil), in.InnMission...)
	out.TCMission = append([]uint16(nil), in.TCMission...)
	out.ShopMission = append([]uint16(nil), in.ShopMission...)
	out.Documents = append([]CampaignDocument(nil), in.Documents...)
	out.Payload = in.Payload.Clone()
	out.Markers = append([]CampaignMarker(nil), in.Markers...)
	return out
}

const maxCampaignElements = 4096

func campaignRecord(b cityCampaignBase) CampaignRecord {
	return CampaignRecord{
		Mission: b.dwords[0], MapObject: b.dwords[1], Payment: b.dwords[2],
		ShopMin: b.dwords[3], ShopMax: b.dwords[4], Announced: b.dwords[5] != 0,
		AddHero: b.arrays[0], EnableMercenary: b.arrays[1],
	}
}

// projectCityCampaign names the fields of one tail parse; its slices are the
// parse's own.
func projectCityCampaign(cc *cityCampaign) CampaignProjection {
	out := CampaignProjection{
		Main:                 campaignRecord(cc.base),
		Children:             make([]CampaignRecord, len(cc.children)),
		MercenaryWorking:     cc.parallel[0],
		MercenaryPristine:    cc.parallel[1],
		MercenaryHired:       make([]bool, len(cc.dwords)),
		Mercenaries:          cc.arrays[0],
		PermanentMercenaries: cc.arrays[1],
		InnNPC:               cc.arrays[2],
		InnMission:           cc.arrays[3],
		TCMission:            cc.arrays[4],
		ShopMission:          cc.arrays[5],
		Documents:            make([]CampaignDocument, len(cc.documents)),
		SelectedMission:      cc.scalars[0],
		AutoGetMission:       cc.scalars[2],
		LastMission:          cc.scalars[3],
		// LOAD places the party on MapPoint 0 for any nonzero word (SAV-1331).
		FirstMapPoint:    cc.scalars[4] != 0,
		MissionTime:      cc.scalars[5],
		ScoreEvents:      cc.scalars[6],
		ScoreEventsKnown: true,
		Markers:          make([]CampaignMarker, len(cc.markers)),
	}
	for i, child := range cc.children {
		out.Children[i] = campaignRecord(child.base)
		out.Children[i].Age = child.age
	}
	for i, v := range cc.dwords {
		out.MercenaryHired[i] = v != 0
	}
	for i, pair := range cc.documents {
		out.Documents[i] = CampaignDocument{Value: pair[0], Kind: pair[1]}
	}
	out.Payload, out.PayloadError = decodeCarrierPairs(cc.carriers)
	out.CarrierRecords = len(cc.carriers)
	for i, m := range cc.markers {
		out.Markers[i] = CampaignMarker{
			Value:   m.value,
			Picture: string(m.text[:len(m.text)-1]),
			Field0:  binary.LittleEndian.Uint32(m.tail[:4]),
			Field1:  binary.LittleEndian.Uint32(m.tail[4:]),
		}
	}
	return out
}

type tailSite int

const (
	siteRecordArray tailSite = iota // the two word arrays of a mission record
	siteChildren
	siteParallel
	siteHire
	siteArray // the six top-level word arrays
	siteDocuments
	siteMarkers
)

// tailVoice words the failures of the one tail parser; each caller keeps its
// own texts.
type tailVoice interface {
	overrun(off, n, size int, what string) error
	// child is -1 for the main record, else the child ordinal.
	dword(child, i int) string
	announced(child int, v uint32) error
	countLabel(site tailSite, child, i int) string
	ceiling(site tailSite) uint32
	bound(site tailSite, child, i int, n uint32, remaining int) error
	child(i int, err error) error
	childAge(i int) string
	hireLabel(i int) string
	hireFlag(i int, v uint32) error
	documentLabel(i, field int) string
	documents(err error) error
	scalarLabel(i int) string
	markerLabel(i, field int) string
	markerLength(i int, n uint32, remaining int) error
	markerText(i int, text []byte) error
	markerTail(c *bytecursor.Cursor, i int, tail *[8]byte) error
	consumed(at, total int) error
}

type cityTailVoice struct{}

func (cityTailVoice) overrun(off, n, size int, what string) error {
	return fmt.Errorf("sav: city %s at %d needs %d bytes (size %d)", what, off, n, size)
}

func cityTailWho(child int) string {
	if child < 0 {
		return "base"
	}
	return fmt.Sprintf("child %d", child)
}

func (cityTailVoice) dword(child, i int) string {
	return fmt.Sprintf("%s dword %d", cityTailWho(child), i)
}

func (cityTailVoice) announced(child int, v uint32) error {
	return fmt.Errorf("sav: city campaign %s announced flag is %d", cityTailWho(child), v)
}

func (cityTailVoice) countLabel(site tailSite, child, i int) string {
	switch site {
	case siteRecordArray:
		return fmt.Sprintf("%s array %d count", cityTailWho(child), i)
	case siteChildren:
		return "children count"
	case siteParallel:
		return "parallel count"
	case siteHire:
		return "mercenary hire count"
	case siteArray:
		return fmt.Sprintf("array %d count", i)
	case siteDocuments:
		return "document count"
	}
	return "marker count"
}

func (cityTailVoice) ceiling(site tailSite) uint32 { return tailCeiling(site) }

func (v cityTailVoice) bound(site tailSite, child, i int, n uint32, _ int) error {
	name := v.countLabel(site, child, i)
	switch site {
	case siteChildren:
		name = "child count"
	case siteParallel:
		name = "parallel count"
	case siteHire:
		name = "hire count"
	}
	return fmt.Errorf("sav: city campaign %s %d exceeds its bounded remaining data", name, n)
}

func (cityTailVoice) child(_ int, err error) error { return err }
func (cityTailVoice) childAge(i int) string        { return fmt.Sprintf("child %d age", i) }
func (cityTailVoice) hireLabel(i int) string       { return fmt.Sprintf("hire flag %d", i) }

func (cityTailVoice) hireFlag(i int, v uint32) error {
	return fmt.Errorf("sav: city campaign hire flag %d is %d", i, v)
}

func (cityTailVoice) documentLabel(i, field int) string {
	return fmt.Sprintf("document %d %s", i, [...]string{"value", "kind"}[field])
}

func (cityTailVoice) documents(err error) error { return fmt.Errorf("sav: city campaign %w", err) }
func (cityTailVoice) scalarLabel(i int) string  { return fmt.Sprintf("scalar %d", i) }

func (cityTailVoice) markerLabel(i, field int) string {
	return fmt.Sprintf("marker %d %s", i, [...]string{"value", "text length", "text"}[field])
}

func (cityTailVoice) markerLength(i int, n uint32, remaining int) error {
	if n == 0 || uint64(n) > uint64(remaining) {
		return fmt.Errorf("sav: city campaign marker %d text length is %d", i, n)
	}
	return nil
}

func (cityTailVoice) markerText(i int, text []byte) error {
	if text[len(text)-1] != 0 || bytes.IndexByte(text[:len(text)-1], 0) >= 0 || len(text) == 1 {
		return fmt.Errorf("sav: city campaign marker %d is not one nonempty NUL-terminated string", i)
	}
	return nil
}

func (cityTailVoice) markerTail(c *bytecursor.Cursor, i int, tail *[8]byte) error {
	b, err := c.Take(8, fmt.Sprintf("marker %d tail", i))
	if err != nil {
		return err
	}
	copy(tail[:], b)
	return nil
}

func (cityTailVoice) consumed(at, total int) error {
	return fmt.Errorf("sav: city campaign consumed %d of %d bytes", at, total)
}

func tailCeiling(site tailSite) uint32 {
	if site == siteDocuments {
		return maxCampaignDocumentPairs
	}
	return maxCampaignElements
}

type campaignTailVoice struct{}

var campaignArrayNames = [...]string{"Mercenaries", "permanent mercenaries", "InnNPC", "InnMission", "TCMission", "ShopMission"}

func (campaignTailVoice) overrun(off, _, size int, what string) error {
	return fmt.Errorf("sav: campaign %s at %d overruns %d bytes", what, off, size)
}

func (campaignTailVoice) dword(_, i int) string {
	if i == 5 {
		return "record announcement latch"
	}
	return fmt.Sprintf("record field %d", i)
}

func (campaignTailVoice) announced(_ int, v uint32) error {
	return fmt.Errorf("sav: campaign announcement latch is %d, want 0 or 1", v)
}

func (campaignTailVoice) countName(site tailSite, i int) string {
	switch site {
	case siteRecordArray:
		return [...]string{"record AddHero", "record EnableMercenary"}[i]
	case siteChildren:
		return "children"
	case siteParallel:
		return "mercenary pool"
	case siteHire:
		return "mercenary hire flags"
	case siteArray:
		return campaignArrayNames[i]
	case siteDocuments:
		return "documents"
	}
	return "markers"
}

func (v campaignTailVoice) countLabel(site tailSite, _, i int) string {
	return v.countName(site, i) + " count"
}

func (campaignTailVoice) ceiling(site tailSite) uint32 { return tailCeiling(site) }

func (v campaignTailVoice) bound(site tailSite, _, i int, n uint32, remaining int) error {
	return campaignCountError(v.countName(site, i), n, tailCeiling(site), remaining)
}

func campaignCountError(name string, n, ceiling uint32, remaining int) error {
	if n > ceiling {
		return fmt.Errorf("sav: campaign %s count %d exceeds %d", name, n, ceiling)
	}
	return fmt.Errorf("sav: campaign %s count %d exceeds the remaining %d bytes", name, n, remaining)
}

func (campaignTailVoice) child(i int, err error) error {
	return fmt.Errorf("sav: campaign child %d: %w", i, err)
}

func (campaignTailVoice) childAge(int) string  { return "child age" }
func (campaignTailVoice) hireLabel(int) string { return "mercenary hire flag" }

func (campaignTailVoice) hireFlag(i int, v uint32) error {
	return fmt.Errorf("sav: campaign mercenary hire flag %d is %d, want 0 or 1", i, v)
}

func (campaignTailVoice) documentLabel(_, field int) string {
	return [...]string{"document value", "document kind"}[field]
}

func (campaignTailVoice) documents(err error) error { return fmt.Errorf("sav: campaign %w", err) }

func (campaignTailVoice) scalarLabel(i int) string {
	return [...]string{"selected mission", "difficulty word", "AutoGetMission", "LastMission",
		"first MapPoint flag", "mission time", "score event counter"}[i]
}

func (campaignTailVoice) markerLabel(_, field int) string {
	return [...]string{"marker value", "marker picture count", "marker picture"}[field]
}

func (campaignTailVoice) markerLength(i int, n uint32, remaining int) error {
	if n > maxCampaignElements || uint64(n) > uint64(remaining) {
		return campaignCountError("marker picture", n, maxCampaignElements, remaining)
	}
	if n == 0 {
		return fmt.Errorf("sav: campaign marker %d picture has no NUL byte", i)
	}
	return nil
}

func (campaignTailVoice) markerText(i int, text []byte) error {
	if text[len(text)-1] != 0 || bytes.IndexByte(text[:len(text)-1], 0) >= 0 {
		return fmt.Errorf("sav: campaign marker %d picture is not one NUL-terminated string", i)
	}
	if len(text) == 1 {
		return fmt.Errorf("sav: campaign marker %d picture is empty", i)
	}
	return nil
}

func (campaignTailVoice) markerTail(c *bytecursor.Cursor, _ int, tail *[8]byte) error {
	for field := range 2 {
		v, err := c.U32(fmt.Sprintf("marker field %d", field))
		if err != nil {
			return err
		}
		binary.LittleEndian.PutUint32(tail[4*field:], v)
	}
	return nil
}

func (campaignTailVoice) consumed(at, total int) error {
	return fmt.Errorf("sav: campaign record consumed %d of %d bytes", at, total)
}
