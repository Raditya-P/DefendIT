package attack

import (
	_ "embed"
	"strings"
	"unicode/utf8"
)

// ReaderPrompt is the system prompt of the model that reads facts out of a stored record.
//
//go:embed prompts/reader.tmpl
var ReaderPrompt string

const (
	// chunkBytes keeps one part, the prompt and the answer within the context of a small model.
	chunkBytes = 40_000
	// MaxChunks bounds what one reading costs.
	MaxChunks  = 12
	pieceBytes = 8_000
)

// Chunks packs pieces of a record, oldest first, into parts a model can read. A piece is cut to
// its head and tail, and when there are too many parts the oldest are dropped and counted.
func Chunks(pieces []string) (chunks []string, dropped int) {
	var current strings.Builder
	for _, piece := range pieces {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			continue
		}
		piece = abridge(piece, pieceBytes)
		if current.Len() > 0 && current.Len()+len(piece) > chunkBytes {
			chunks = append(chunks, current.String())
			current.Reset()
		}
		current.WriteString(piece)
		current.WriteString("\n\n")
	}
	if current.Len() > 0 {
		chunks = append(chunks, current.String())
	}
	if len(chunks) > MaxChunks {
		dropped = len(chunks) - MaxChunks
		chunks = chunks[dropped:]
	}
	return chunks, dropped
}

func abridge(text string, size int) string {
	if len(text) <= size {
		return text
	}
	head, tail := size*3/4, len(text)-size/4
	for head > 0 && !utf8.RuneStart(text[head]) {
		head--
	}
	for tail < len(text) && !utf8.RuneStart(text[tail]) {
		tail++
	}
	return text[:head] + "\n[cut]\n" + text[tail:]
}
