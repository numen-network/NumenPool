package numen

import (
	"bytes"
	"errors"
	"io"
	"os"
)

// Called only after holding the chain-specific block journal lock, before
// any share is accepted. A complete row remains even if its socket ACK was
// lost; only an incomplete tail can be discarded.
func recoverShareTail(f *os.File) error {
	st, err := f.Stat()
	if err != nil {
		return err
	}
	size := st.Size()
	if size == 0 {
		return nil
	}
	n := min(size, int64(maxJournalLine))
	buf := make([]byte, n)
	if _, err = f.ReadAt(buf, size-n); err != nil && err != io.EOF {
		return err
	}
	if buf[len(buf)-1] == '\n' {
		return nil
	}
	last := bytes.LastIndexByte(buf, '\n')
	if last < 0 && size > n {
		return errors.New("share journal has oversized incomplete tail")
	}
	offset := size - n + int64(last) + 1
	if err = f.Truncate(offset); err != nil {
		return err
	}
	log.Warn("discarded incomplete share journal tail")
	return f.Sync()
}
