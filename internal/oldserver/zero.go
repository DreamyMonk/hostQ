package oldserver

import (
	"bufio"
	"errors"
	"io"
)

// zeroReader reads texts that each end with a zero byte.
type zeroReader struct{ in *bufio.Reader }

func newZeroReader(r io.Reader) *zeroReader { return &zeroReader{bufio.NewReaderSize(r, 64<<10)} }

func (z *zeroReader) next() (string, error) {
	text, err := z.in.ReadSlice(0)
	if err == io.EOF && len(text) > 0 {
		return "", io.ErrUnexpectedEOF
	}
	if errors.Is(err, bufio.ErrBufferFull) {
		return "", errors.New("a name is too long")
	}
	if err != nil {
		return "", err
	}
	return string(text[:len(text)-1]), nil
}
