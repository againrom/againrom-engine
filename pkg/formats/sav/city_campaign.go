package sav

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"againrom/pkg/formats/bytecursor"
)

// cityCampaign retains the two not-yet-named campaign scalars as typed u32s,
// while the public CampaignProjection exposes only fields whose meanings are
// established. This is semantic provenance, not a copy of TailRest.
type cityCampaignBase struct {
	dwords [6]uint32
	arrays [2][]uint16
}

type cityCampaignChild struct {
	base cityCampaignBase
	age  uint32
}

type cityCampaignMarker struct {
	value uint32
	text  []byte
	tail  [8]byte
}

type cityCampaign struct {
	base      cityCampaignBase
	children  []cityCampaignChild
	parallel  [2][]uint16
	dwords    []uint32
	arrays    [6][]uint16
	documents [][2]uint32
	// carriers are the document pairs whose kind has the high bit set, in
	// file order. They are written after documents.
	carriers [][2]uint32
	scalars  [7]uint32
	markers  []cityCampaignMarker
}

func parseCityCampaign(raw []byte) (*cityCampaign, error) {
	return parseCampaignTail(raw, cityTailVoice{})
}

// parseCampaignTail is the one parser of the campaign tail. The voice only
// words the failures; it never changes what is accepted. Bytes after the
// record are read by nobody and written by no SAVE (SAV-PHYSUFFIX-237).
func parseCampaignTail(raw []byte, v tailVoice) (*cityCampaign, error) {
	c := &bytecursor.Cursor{B: raw, Fail: v.overrun}
	count := func(site tailSite, child, i int, min int) (int, error) {
		n, err := c.U32(v.countLabel(site, child, i))
		if err != nil {
			return 0, err
		}
		if n > v.ceiling(site) || uint64(n) > uint64(c.Remaining()/min) {
			return 0, v.bound(site, child, i, n, c.Remaining())
		}
		return int(n), nil
	}
	readArray := func(site tailSite, child, i int) ([]uint16, error) {
		n, err := count(site, child, i, 2)
		if err != nil {
			return nil, err
		}
		b, err := c.Take(2*n, v.countLabel(site, child, i))
		if err != nil {
			return nil, err
		}
		return leWords(b), nil
	}
	readBase := func(child int) (cityCampaignBase, error) {
		var b cityCampaignBase
		var err error
		for i := range b.dwords {
			b.dwords[i], err = c.U32(v.dword(child, i))
			if err != nil {
				return b, err
			}
		}
		for i := range b.arrays {
			b.arrays[i], err = readArray(siteRecordArray, child, i)
			if err != nil {
				return b, err
			}
		}
		return b, nil
	}

	p := &cityCampaign{}
	var err error
	if p.base, err = readBase(-1); err != nil {
		return nil, err
	}
	children, err := count(siteChildren, 0, 0, 36)
	if err != nil {
		return nil, err
	}
	p.children = make([]cityCampaignChild, children)
	for i := range p.children {
		if p.children[i].base, err = readBase(i); err != nil {
			return nil, v.child(i, err)
		}
		if p.children[i].age, err = c.U32(v.childAge(i)); err != nil {
			return nil, v.child(i, err)
		}
	}
	parallel, err := count(siteParallel, 0, 0, 4)
	if err != nil {
		return nil, err
	}
	for side := range p.parallel {
		b, err := c.Take(2*parallel, "")
		if err != nil {
			return nil, err
		}
		p.parallel[side] = leWords(b)
	}
	hires, err := count(siteHire, 0, 0, 4)
	if err != nil {
		return nil, err
	}
	p.dwords = make([]uint32, hires)
	for i := range p.dwords {
		p.dwords[i], err = c.U32(v.hireLabel(i))
		if err != nil {
			return nil, err
		}
	}
	for i := range p.arrays {
		p.arrays[i], err = readArray(siteArray, 0, i)
		if err != nil {
			return nil, err
		}
	}
	documents, err := count(siteDocuments, 0, 0, 8)
	if err != nil {
		return nil, err
	}
	pairs := make([][2]uint32, documents)
	for i := range pairs {
		if pairs[i][0], err = c.U32(v.documentLabel(i, 0)); err != nil {
			return nil, err
		}
		if pairs[i][1], err = c.U32(v.documentLabel(i, 1)); err != nil {
			return nil, err
		}
	}
	if p.documents, p.carriers, err = splitDocumentPairs(pairs); err != nil {
		return nil, v.documents(err)
	}
	if p.documents == nil {
		p.documents = [][2]uint32{}
	}
	for i := range p.scalars {
		if p.scalars[i], err = c.U32(v.scalarLabel(i)); err != nil {
			return nil, err
		}
	}
	markers, err := count(siteMarkers, 0, 0, 17)
	if err != nil {
		return nil, err
	}
	p.markers = make([]cityCampaignMarker, markers)
	for i := range p.markers {
		m := &p.markers[i]
		if m.value, err = c.U32(v.markerLabel(i, 0)); err != nil {
			return nil, err
		}
		n, err := c.U32(v.markerLabel(i, 1))
		if err != nil {
			return nil, err
		}
		if err := v.markerLength(i, n, c.Remaining()); err != nil {
			return nil, err
		}
		text, err := c.Take(int(n), "")
		if err != nil {
			return nil, err
		}
		if err := v.markerText(i, text); err != nil {
			return nil, err
		}
		m.text = append([]byte(nil), text...)
		if err := v.markerTail(c, i, &m.tail); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func cloneCityCampaign(source *cityCampaign) *cityCampaign {
	cloneBase := func(source cityCampaignBase) cityCampaignBase {
		out := source
		for i := range out.arrays {
			out.arrays[i] = append([]uint16(nil), source.arrays[i]...)
		}
		return out
	}
	out := &cityCampaign{base: cloneBase(source.base), dwords: append([]uint32(nil), source.dwords...), documents: append([][2]uint32(nil), source.documents...), carriers: append([][2]uint32(nil), source.carriers...), scalars: source.scalars}
	out.children = make([]cityCampaignChild, len(source.children))
	for i := range source.children {
		out.children[i] = cityCampaignChild{base: cloneBase(source.children[i].base), age: source.children[i].age}
	}
	for i := range source.parallel {
		out.parallel[i] = append([]uint16(nil), source.parallel[i]...)
	}
	for i := range source.arrays {
		out.arrays[i] = append([]uint16(nil), source.arrays[i]...)
	}
	out.markers = make([]cityCampaignMarker, len(source.markers))
	for i := range source.markers {
		out.markers[i] = source.markers[i]
		out.markers[i].text = append([]byte(nil), source.markers[i].text...)
	}
	return out
}

func serializeCityCampaign(p *cityCampaign) ([]byte, error) {
	if p == nil {
		return nil, fmt.Errorf("sav: city campaign is nil")
	}
	if len(p.parallel[0]) != len(p.parallel[1]) {
		return nil, fmt.Errorf("sav: city campaign parallel arrays have %d and %d elements", len(p.parallel[0]), len(p.parallel[1]))
	}
	validateCount := func(what string, n int) error {
		if n > maxCampaignElements {
			return fmt.Errorf("sav: city campaign %s count %d exceeds %d", what, n, maxCampaignElements)
		}
		return nil
	}
	appendArray := func(dst []byte, what string, values []uint16) ([]byte, error) {
		if err := validateCount(what, len(values)); err != nil {
			return nil, err
		}
		dst = cityAppendU32(dst, uint32(len(values)))
		for _, v := range values {
			dst = cityAppendU16(dst, v)
		}
		return dst, nil
	}
	appendBase := func(dst []byte, what string, b cityCampaignBase) ([]byte, error) {
		for _, v := range b.dwords {
			dst = cityAppendU32(dst, v)
		}
		var err error
		for i, values := range b.arrays {
			dst, err = appendArray(dst, fmt.Sprintf("%s array %d", what, i), values)
			if err != nil {
				return nil, err
			}
		}
		return dst, nil
	}
	var out []byte
	var err error
	if out, err = appendBase(out, "base", p.base); err != nil {
		return nil, err
	}
	for _, pair := range []struct {
		name string
		n    int
	}{{"children", len(p.children)}, {"parallel", len(p.parallel[0])}, {"hire flags", len(p.dwords)}, {"documents", len(p.documents)}, {"markers", len(p.markers)}} {
		if err := validateCount(pair.name, pair.n); err != nil {
			return nil, err
		}
	}
	out = cityAppendU32(out, uint32(len(p.children)))
	for i, child := range p.children {
		if out, err = appendBase(out, fmt.Sprintf("child %d", i), child.base); err != nil {
			return nil, err
		}
		out = cityAppendU32(out, child.age)
	}
	out = cityAppendU32(out, uint32(len(p.parallel[0])))
	for _, values := range p.parallel {
		for _, v := range values {
			out = cityAppendU16(out, v)
		}
	}
	out = cityAppendU32(out, uint32(len(p.dwords)))
	for _, v := range p.dwords {
		out = cityAppendU32(out, v)
	}
	for i, values := range p.arrays {
		if out, err = appendArray(out, fmt.Sprintf("array %d", i), values); err != nil {
			return nil, err
		}
	}
	if len(p.documents)+len(p.carriers) > maxCampaignDocumentPairs {
		return nil, fmt.Errorf("sav: city campaign document count %d exceeds %d", len(p.documents)+len(p.carriers), maxCampaignDocumentPairs)
	}
	out = cityAppendU32(out, uint32(len(p.documents)+len(p.carriers)))
	for i, document := range p.documents {
		if IsCarrierKind(document[1]) {
			return nil, fmt.Errorf("sav: city campaign document %d kind is %d", i, document[1])
		}
		out = cityAppendU32(out, document[0])
		out = cityAppendU32(out, document[1])
	}
	for i, carrier := range p.carriers {
		if !IsCarrierKind(carrier[1]) {
			return nil, fmt.Errorf("sav: city campaign carrier %d kind is %d", i, carrier[1])
		}
		out = cityAppendU32(out, carrier[0])
		out = cityAppendU32(out, carrier[1])
	}
	for _, v := range p.scalars {
		out = cityAppendU32(out, v)
	}
	out = cityAppendU32(out, uint32(len(p.markers)))
	for i, marker := range p.markers {
		if len(marker.text) < 2 || marker.text[len(marker.text)-1] != 0 || bytes.IndexByte(marker.text[:len(marker.text)-1], 0) >= 0 {
			return nil, fmt.Errorf("sav: city campaign marker %d is not one nonempty NUL-terminated string", i)
		}
		out = cityAppendU32(out, marker.value)
		out = cityAppendU32(out, uint32(len(marker.text)))
		out = append(out, marker.text...)
		out = append(out, marker.tail[:]...)
	}
	return out, nil
}

// campaignRecordToBase converts one CampaignRecord (the public, named shape)
// to the raw six-dword-plus-two-array cityCampaignBase the wire format
// stores, shared by the main record and every child. It is the one place
// that maps Mission/MapObject/Payment/ShopMin/ShopMax/Announced onto their
// fixed dword slots, so applyCityCampaignProjection and a direct
// File.SetCampaignChildren edit cannot disagree about the mapping.
func campaignRecordToBase(record CampaignRecord) (cityCampaignBase, error) {
	if len(record.AddHero) > maxCampaignElements || len(record.EnableMercenary) > maxCampaignElements {
		return cityCampaignBase{}, fmt.Errorf("campaign record arrays exceed %d elements", maxCampaignElements)
	}
	b := cityCampaignBase{dwords: [6]uint32{record.Mission, record.MapObject, record.Payment, record.ShopMin, record.ShopMax}}
	if record.Announced {
		b.dwords[5] = 1
	}
	b.arrays[0] = append([]uint16(nil), record.AddHero...)
	b.arrays[1] = append([]uint16(nil), record.EnableMercenary...)
	return b, nil
}

// heldFlag is the word a flag is written as: the word the file held while it
// says the same, else 1 or 0. The hire flags and the announcement latch are
// loaded and written as they are (SAV-CAMPPROG-071), and any nonzero word is
// set (REG-SCN-065, MERC-HIRE-003).
func heldFlag(held uint32, set bool) uint32 {
	switch {
	case (held != 0) == set:
		return held
	case set:
		return 1
	}
	return 0
}

func applyCityCampaignProjection(dst *cityCampaign, update CampaignProjection) error {
	if dst == nil {
		return fmt.Errorf("sav: city campaign provenance is nil")
	}
	if update.Main.Age != 0 {
		return fmt.Errorf("sav: city campaign main record cannot carry Age=%d", update.Main.Age)
	}
	if len(update.Children) > maxCampaignElements || len(update.MercenaryWorking) > maxCampaignElements || len(update.MercenaryHired) > maxCampaignElements ||
		len(update.Documents) > maxCampaignElements || len(update.Markers) > maxCampaignElements {
		return fmt.Errorf("sav: city campaign update exceeds the %d-element bound", maxCampaignElements)
	}
	if len(update.MercenaryWorking) != len(update.MercenaryPristine) {
		return fmt.Errorf("sav: city campaign working/pristine pools have %d and %d elements", len(update.MercenaryWorking), len(update.MercenaryPristine))
	}
	base, err := campaignRecordToBase(update.Main)
	if err != nil {
		return err
	}
	children := make([]cityCampaignChild, len(update.Children))
	for i, record := range update.Children {
		children[i].base, err = campaignRecordToBase(record)
		if err != nil {
			return fmt.Errorf("sav: city campaign child %d: %w", i, err)
		}
		children[i].age = record.Age
	}
	for name, n := range map[string]int{
		"Mercenaries": len(update.Mercenaries), "PermanentMercenaries": len(update.PermanentMercenaries),
		"InnNPC": len(update.InnNPC), "InnMission": len(update.InnMission), "TCMission": len(update.TCMission), "ShopMission": len(update.ShopMission),
	} {
		if n > maxCampaignElements {
			return fmt.Errorf("sav: city campaign %s has %d elements", name, n)
		}
	}
	latch := func(b *cityCampaignBase, was cityCampaignBase) {
		if was.dwords[0] == b.dwords[0] {
			b.dwords[5] = heldFlag(was.dwords[5], b.dwords[5] != 0)
		}
	}
	latch(&base, dst.base)
	for i := range children[:min(len(children), len(dst.children))] {
		latch(&children[i].base, dst.children[i].base)
	}
	dst.base = base
	dst.children = children
	dst.parallel[0] = append([]uint16(nil), update.MercenaryWorking...)
	dst.parallel[1] = append([]uint16(nil), update.MercenaryPristine...)
	hires := make([]uint32, len(update.MercenaryHired))
	copy(hires, dst.dwords)
	for i, hired := range update.MercenaryHired {
		hires[i] = heldFlag(hires[i], hired)
	}
	dst.dwords = hires
	dst.arrays[0] = append([]uint16(nil), update.Mercenaries...)
	dst.arrays[1] = append([]uint16(nil), update.PermanentMercenaries...)
	dst.arrays[2] = append([]uint16(nil), update.InnNPC...)
	dst.arrays[3] = append([]uint16(nil), update.InnMission...)
	dst.arrays[4] = append([]uint16(nil), update.TCMission...)
	dst.arrays[5] = append([]uint16(nil), update.ShopMission...)
	carriers, err := carrierPairs(update.Payload)
	if err != nil {
		return err
	}
	dst.carriers = carriers
	dst.documents = make([][2]uint32, len(update.Documents))
	for i, document := range update.Documents {
		if IsCarrierKind(document.Kind) {
			return fmt.Errorf("sav: city campaign document %d kind is %d", i, document.Kind)
		}
		dst.documents[i] = [2]uint32{document.Value, document.Kind}
	}
	// Scalar 1 remains the unnamed lawful-source value. Old gob projections
	// lack ScoreEventsKnown and must not zero the source's FAME counter.
	dst.scalars[0] = update.SelectedMission
	dst.scalars[2] = update.AutoGetMission
	dst.scalars[3] = update.LastMission
	if update.FirstMapPoint {
		dst.scalars[4] = 1
	} else {
		dst.scalars[4] = 0
	}
	dst.scalars[5] = update.MissionTime
	if update.ScoreEventsKnown {
		dst.scalars[6] = update.ScoreEvents
	}
	dst.markers = make([]cityCampaignMarker, len(update.Markers))
	for i, marker := range update.Markers {
		if marker.Picture == "" || strings.IndexByte(marker.Picture, 0) >= 0 {
			return fmt.Errorf("sav: city campaign marker %d picture is empty or contains NUL", i)
		}
		dst.markers[i].value = marker.Value
		dst.markers[i].text = append(append([]byte(nil), marker.Picture...), 0)
		binary.LittleEndian.PutUint32(dst.markers[i].tail[0:4], marker.Field0)
		binary.LittleEndian.PutUint32(dst.markers[i].tail[4:8], marker.Field1)
	}
	return nil
}
