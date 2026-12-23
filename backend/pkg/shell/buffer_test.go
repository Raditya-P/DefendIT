package shell

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuffer_Write_KeepsTheLastBytes(t *testing.T) {
	b := newBuffer(8)
	b.write([]byte("abcde"))
	b.write([]byte("fghij"))
	assert.Equal(t, int64(2), b.start())
	assert.Equal(t, "cdefghij", string(b.read(b.start(), 100)))
	assert.Equal(t, "cde", string(b.read(b.start(), 3)))

	b.write([]byte(strings.Repeat("x", 20) + "12345678"))
	assert.Equal(t, "12345678", string(b.read(b.start(), 100)))
}

func TestBuffer_Resume_SkipsTheRestOfASplitCharacter(t *testing.T) {
	b := newBuffer(4)
	b.write([]byte("é€!"))
	assert.Equal(t, "€!", string(b.read(b.resume(), 100)))

	b.write([]byte("ab"))
	assert.Equal(t, "!ab", string(b.read(b.resume(), 100)))
}
