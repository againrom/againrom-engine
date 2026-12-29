package sav

import "fmt"

const maxCampaignDocumentPairs = 65536

// RawDocument stores a high-bit pair and the number of ordinary documents
// before it. Appending a grant leaves every saved position unchanged.
type RawDocument struct {
	After uint32
	Value uint32
	Kind  uint32
}

func rawDocumentKind(kind uint32) bool { return kind&(1<<31) != 0 }

func splitDocumentPairs(pairs [][2]uint32) (docs [][2]uint32, raw []RawDocument, err error) {
	for _, pair := range pairs {
		if rawDocumentKind(pair[1]) {
			raw = append(raw, RawDocument{After: uint32(len(docs)), Value: pair[0], Kind: pair[1]})
		} else {
			docs = append(docs, pair)
		}
	}
	if len(docs) > maxCampaignElements {
		return nil, nil, fmt.Errorf("document count %d exceeds %d", len(docs), maxCampaignElements)
	}
	return docs, raw, nil
}

func validateDocumentPairs(docs [][2]uint32, raw []RawDocument) error {
	if len(raw) > maxCampaignDocumentPairs-len(docs) {
		return fmt.Errorf("sav: campaign document list exceeds bound")
	}
	for i, d := range docs {
		if rawDocumentKind(d[1]) {
			return fmt.Errorf("sav: campaign document %d kind is %d", i, d[1])
		}
	}
	for i, p := range raw {
		if !rawDocumentKind(p.Kind) || p.After > uint32(len(docs)) || i > 0 && p.After < raw[i-1].After {
			return fmt.Errorf("sav: invalid raw document %d", i)
		}
	}
	return nil
}

func appendDocumentPairs(out []byte, docs [][2]uint32, raw []RawDocument) ([]byte, error) {
	if err := validateDocumentPairs(docs, raw); err != nil {
		return nil, err
	}
	out = cityAppendU32(out, uint32(len(docs)+len(raw)))
	for i := 0; i <= len(docs); i++ {
		for len(raw) > 0 && raw[0].After == uint32(i) {
			out = cityAppendU32(out, raw[0].Value)
			out = cityAppendU32(out, raw[0].Kind)
			raw = raw[1:]
		}
		if i < len(docs) {
			out = cityAppendU32(out, docs[i][0])
			out = cityAppendU32(out, docs[i][1])
		}
	}
	return out, nil
}
