package scratch

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const MaxRecordSize = 1024 * 1024 // 1 MiB

var ErrRecordTooLarge = errors.New("record too large")

func WriteRecordSingleWrite(w io.Writer, payload []byte) error {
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

func WriteRecordSeparateWrite(w io.Writer, payload []byte) error {
	if uint64(len(payload)) > MaxRecordSize {
		return ErrRecordTooLarge
	}

	payloadLen := len(payload)

	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(payloadLen))

	// Write header
	n, err := w.Write(header[:])
	if err != nil {
		return fmt.Errorf("write record length: %w", err)
	}

	if n != len(header) {
		return io.ErrShortWrite
	}

	n, err = w.Write(payload)

	if err != nil {
		return err
	}

	if n != payloadLen {
		return io.ErrShortWrite
	}

	return nil
}

func WriteRecord(w io.Writer, payload []byte) error {
	return WriteRecordSeparateWrite(w, payload)
}

func WriteRecordWithMode(w io.Writer, payload []byte, singleWrite bool) error {
	if singleWrite {
		return WriteRecordSingleWrite(w, payload)
	}
	return WriteRecord(w, payload)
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
