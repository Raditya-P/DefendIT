package report

import (
	"strings"

	"defendit/pkg/integrity"
)

// Identifier is a concrete value a reader may act on, and that a model can get wrong.
type Identifier struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
	// Place names the part of the report the value was read from.
	Place string `json:"place"`
}

// MaxIdentifiers bounds what one report checks against its flow.
const MaxIdentifiers = 500

// Identifiers returns the distinct values in text, in the order they appear within each kind.
// A network is listed as an address; secrets and whole URLs are not listed.
func Identifiers(place, text string) []Identifier {
	var found []Identifier
	for _, value := range integrity.Extract(text) {
		kind := value.Kind
		switch kind {
		case integrity.KindURL, integrity.KindToken, integrity.KindUserPass:
			continue
		case integrity.KindCIDR:
			kind = integrity.KindIP
		case integrity.KindHash:
			if length := len(value.Text); length != 32 && length != 40 && length != 64 && length != 128 {
				continue
			}
		}
		found = append(found, Identifier{Kind: string(kind), Value: value.Text, Place: place})
	}
	return found
}

// Identifiers returns the distinct values of the narrative, the findings and the parts listed as not
// tested, each with the first place it appears in, at most MaxIdentifiers of them.
func (in Input) Identifiers() []Identifier {
	var found []Identifier
	seen := map[string]bool{}
	collect := func(place string, texts ...string) {
		for _, identifier := range Identifiers(place, strings.Join(texts, "\n")) {
			if key := identifier.Kind + " " + identifier.Value; !seen[key] && len(found) < MaxIdentifiers {
				seen[key] = true
				found = append(found, identifier)
			}
		}
	}

	for _, part := range in.written() {
		collect(part.place, part.text)
	}
	for _, f := range Sorted(in.Findings) {
		collect(f.Title, f.Title, f.Target, f.CVE, f.Description, f.ProofOfConcept, f.Impact, f.Remediation)
	}
	if in.Layout.Uses(BlockCoverage) {
		for _, gap := range in.listedGaps() {
			if !gap.Altered {
				collect(blockTitles[BlockCoverage], gap.Address)
			}
		}
	}
	return found
}
