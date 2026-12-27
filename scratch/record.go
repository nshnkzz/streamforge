package scratch

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const MaxRecordSize = 1024 * 1024 // 1 MiB

var ErrRecordTooLarge = errors.New("record too large")

// WriteRecord writes the 4-byte big-endian length header and the payload in a
// single Write call. See docs/design.md for why one call is used instead of two.
func WriteRecord(w io.Writer, payload []byte) error {
	if len(payload) > MaxRecordSize {
		return ErrRecordTooLarge
	}
	record := make([]byte, 4+len(payload))

	binary.BigEndian.PutUint32(record[:4], uint32(len(payload)))

	copy(record[4:], payload)

	n, err := w.Write(record)

	if err != nil {
		return fmt.Errorf("write record: %w", err)
	}

	if n != len(record) {
		return io.ErrShortWrite
	}

	return nil
}

func ReadRecord(r io.Reader) ([]byte, error) {
	var length uint32

	if err := binary.Read(r, binary.BigEndian, &length); err != nil {
		return nil, err
	}

	if length > MaxRecordSize {
		return nil, ErrRecordTooLarge
	}

	payload := make([]byte, length)

	// Read the entire payload
	_, err := io.ReadFull(r, payload)

	if err == io.EOF {
		return nil, io.ErrUnexpectedEOF
	}

	if err != nil {
		return nil, err
	}

	return payload, nil
}
