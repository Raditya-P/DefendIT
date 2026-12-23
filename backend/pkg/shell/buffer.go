package shell

// buffer keeps the last bytes a terminal wrote and addresses them by their position in the whole output, so
// that every reader is a number and a slow one costs no memory.
type buffer struct {
	data []byte
	end  int64
}

func newBuffer(size int) *buffer {
	return &buffer{data: make([]byte, size)}
}

func (b *buffer) start() int64 {
	return max(0, b.end-int64(len(b.data)))
}

func (b *buffer) write(p []byte) {
	if len(p) > len(b.data) {
		b.end += int64(len(p) - len(b.data))
		p = p[len(p)-len(b.data):]
	}
	at := int(b.end % int64(len(b.data)))
	n := copy(b.data[at:], p)
	copy(b.data, p[n:])
	b.end += int64(len(p))
}

// read copies at most limit bytes from position from, which must lie between start and end.
func (b *buffer) read(from int64, limit int) []byte {
	n := int(min(int64(limit), b.end-from))
	if n <= 0 {
		return nil
	}
	out := make([]byte, n)
	at := int(from % int64(len(b.data)))
	copied := copy(out, b.data[at:])
	copy(out[copied:], b.data)

	return out
}

// resume is where a reader that lost the beginning starts: past what is left of a split UTF-8 sequence.
func (b *buffer) resume() int64 {
	from := b.start()
	if from == 0 {
		return 0
	}
	for i := 0; i < 3 && from < b.end && b.data[from%int64(len(b.data))]&0xC0 == 0x80; i++ {
		from++
	}
	return from
}
