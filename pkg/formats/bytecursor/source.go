package bytecursor

import "io"

// Source is a stream read by parts: its bytes in memory, or a reader of them.
type Source struct {
	data []byte
	r    io.ReaderAt
	size int64
}

// InMemory is data as a source. The caller changes data no more.
func InMemory(data []byte) Source { return Source{data: data, size: int64(len(data))} }

// InParts is the stream of size bytes under r.
func InParts(r io.ReaderAt, size int64) Source { return Source{r: r, size: size} }

// Size is the length of the stream.
func (s Source) Size() int64 { return s.size }

// Part is the n bytes at at, which lie inside the stream and which the caller
// only reads: a slice of the stream in memory, or a new one read for the call.
func (s Source) Part(at int64, n int) ([]byte, error) {
	if s.r == nil {
		return s.data[at : at+int64(n)], nil
	}
	b := make([]byte, n)
	if got, err := s.r.ReadAt(b, at); got < n {
		if err == nil || err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return b, nil
}
