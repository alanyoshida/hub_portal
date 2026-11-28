package hubmenu

import (
	"bytes"
	"io"
)

// Tag is what the gateway adds to a system's page: the menu loads itself
// from the Hub, after the page is parsed.
const Tag = `<script src="/_hub/menu.js" defer data-hub-menu></script>`

// holdBack is how many bytes may be the start of "<head" or "</body" cut
// between two reads, plus the character after "<head".
const holdBack = 6

// maxHeadTag bounds the wait for the ">" that closes "<head ...".
const maxHeadTag = 1024

// injector streams a page and inserts Tag once: right after the opening
// <head> tag, or before </body> if that comes first, or at the end. Bytes
// that cannot be part of either tag go out at once, so streaming pages keep
// streaming.
type injector struct {
	src     io.Reader
	out     []byte // ready to hand out
	pending []byte // read but not scanned to the end yet
	done    bool   // Tag already placed
	eof     bool
	err     error
	chunk   []byte
}

func newInjector(src io.Reader) *injector {
	return &injector{src: src, chunk: make([]byte, 32<<10)}
}

func (r *injector) Read(p []byte) (int, error) {
	for len(r.out) == 0 {
		if r.eof {
			return 0, r.err
		}
		if r.done && len(r.pending) == 0 {
			return r.src.Read(p)
		}
		n, err := r.src.Read(r.chunk)
		r.pending = append(r.pending, r.chunk[:n]...)
		if err != nil {
			r.eof, r.err = true, err
		}
		r.scan()
	}
	n := copy(p, r.out)
	r.out = r.out[n:]
	return n, nil
}

// scan moves from pending to out everything that is settled, placing Tag
// when it finds where.
func (r *injector) scan() {
	if r.done {
		r.out = append(r.out, r.pending...)
		r.pending = r.pending[:0]
		return
	}
	data := r.pending
	if at, ok := insertionPoint(data, r.eof); ok {
		r.out = append(r.out, data[:at]...)
		r.out = append(r.out, Tag...)
		r.out = append(r.out, data[at:]...)
		r.pending, r.done = nil, true
		return
	}
	if r.eof {
		r.out = append(append(r.out, data...), Tag...)
		r.pending, r.done = nil, true
		return
	}
	keep := keepFrom(data)
	r.out = append(r.out, data[:keep]...)
	r.pending = append([]byte(nil), data[keep:]...)
}

// insertionPoint finds where Tag goes in data, if that is settled yet.
func insertionPoint(data []byte, eof bool) (int, bool) {
	lower := bytes.ToLower(data)
	for i := 0; i < len(lower); i++ {
		if lower[i] != '<' {
			continue
		}
		rest := lower[i:]
		switch {
		case bytes.HasPrefix(rest, []byte("</body")):
			return i, true
		case bytes.HasPrefix(rest, []byte("<head")):
			if len(rest) == 5 {
				return 0, false // the next byte decides; wait for it
			}
			if c := rest[5]; c != '>' && c != '/' && !isSpace(c) {
				continue // <header> or another tag
			}
			if end := bytes.IndexByte(rest, '>'); end >= 0 {
				return i + end + 1, true
			}
			if len(rest) > maxHeadTag || eof {
				return i, true
			}
			return 0, false
		}
	}
	return 0, false
}

// keepFrom is where the bytes that may start a tag begin: an unfinished
// "<head ..." or a short tail that may grow into "<head" or "</body".
func keepFrom(data []byte) int {
	lower := bytes.ToLower(data)
	if i := bytes.LastIndex(lower, []byte("<head")); i >= 0 && bytes.IndexByte(lower[i:], '>') < 0 {
		return i
	}
	start := max(len(data)-holdBack, 0)
	if i := bytes.IndexByte(lower[start:], '<'); i >= 0 {
		return start + i
	}
	return len(data)
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}
