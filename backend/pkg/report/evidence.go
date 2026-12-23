package report

import "strings"

// Evidence tells which identifiers a flow has seen. It reads each text once however many
// identifiers it looks for: a long flow holds hundreds of megabytes of output.
type Evidence struct {
	wanted []Identifier
	values []string
	seen   []bool
	left   int
	// index holds the positions in wanted by the first two bytes of the value.
	index [1 << 16][]int
}

func NewEvidence(wanted []Identifier) *Evidence {
	e := &Evidence{wanted: wanted, values: make([]string, len(wanted)), seen: make([]bool, len(wanted)), left: len(wanted)}
	for i, identifier := range wanted {
		value := strings.ToLower(identifier.Value)
		e.values[i] = value
		switch len(value) {
		case 0:
		case 1:
			for second := range 1 << 8 {
				e.index[bucket(value[0], byte(second))] = append(e.index[bucket(value[0], byte(second))], i)
			}
		default:
			e.index[bucket(value[0], value[1])] = append(e.index[bucket(value[0], value[1])], i)
		}
	}
	return e
}

// Add looks for the identifiers in one text the flow has seen.
func (e *Evidence) Add(text string) {
	if strings.IndexByte(text, '\x1b') >= 0 {
		text = ansiSequence.ReplaceAllString(text, "")
	}
	text = strings.ToLower(text)
	for start := 0; start < len(text) && e.left > 0; start++ {
		var second byte
		if start+1 < len(text) {
			second = text[start+1]
		}
		for _, i := range e.index[bucket(text[start], second)] {
			if !e.seen[i] && strings.HasPrefix(text[start:], e.values[i]) && e.wanted[i].whole(text, start, start+len(e.values[i])) {
				e.seen[i] = true
				e.left--
			}
		}
	}
}

// Complete reports that every identifier was seen, so that no further text can matter.
func (e *Evidence) Complete() bool {
	return e.left == 0
}

// Unseen returns the identifiers no text contained, never nil.
func (e *Evidence) Unseen() []Identifier {
	unseen := make([]Identifier, 0, e.left)
	for i, identifier := range e.wanted {
		if !e.seen[i] {
			unseen = append(unseen, identifier)
		}
	}
	return unseen
}

func bucket(first, second byte) int {
	return int(first)<<8 | int(second)
}

// whole tells that lower-case text[start:end] is the value itself and not a part of a longer one:
// 10.0.0.1 is not in 10.0.0.12 or 110.0.0.1, yet it may end a sentence.
func (i Identifier) whole(text string, start, end int) bool {
	at := func(position int) byte {
		if position < 0 || position >= len(text) {
			return ' '
		}
		return text[position]
	}

	switch {
	case i.Kind == "ip" && strings.Contains(i.Value, ":"):
		return !isHextet(at(start-1)) && !isHextet(at(end))
	case i.Kind == "ip" || i.Kind == "port":
		return !continues(at(start-1), at(start-2)) && !continues(at(end), at(end+1))
	case i.Kind == "path":
		return !isWord(at(end))
	default:
		return !isWord(at(start-1)) && !isWord(at(end))
	}
}

func continues(next, afterNext byte) bool {
	return isDigit(next) || next == '.' && isDigit(afterNext)
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isHextet(b byte) bool {
	return isDigit(b) || b >= 'a' && b <= 'f' || b == ':'
}

func isWord(b byte) bool {
	return isDigit(b) || b >= 'a' && b <= 'z' || b == '_' || b == '-'
}
