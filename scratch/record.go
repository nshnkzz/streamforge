package scratch

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const MaxRecordSize = 1024 * 1024 // 1 MiB
var ErrRecordTooLarge = errors.New("record too large")

func WriteRecord(w io.Writer, payload []byte) error {
	if uint64(len(payload)) > MaxRecordSize {
		return ErrRecordTooLarge
	}

	// Calculate payload length
	payloadLen := len(payload)

	// Write length as a 4-byte big-endian integer
	if err := binary.Write(w, binary.BigEndian, uint32(payloadLen)); err != nil {
		return fmt.Errorf("write record length: %w", err)
	}

	// Write payload
	n, err := w.Write(payload)

	// Handle errors
	if err != nil {
		return err
	}

	if n != payloadLen {
		// return err for inc write
		return io.ErrShortWrite
	}

	return nil
}

func ReadRecord(r io.Reader) ([]byte, error) {
	// 1. Declare a uint32 variable for length
	var length uint32

	// 2. Read the 4-byte length using binary.Read
	// 3. Handle header read errors
	if err := binary.Read(r, binary.BigEndian, &length); err != nil {
		return nil, err
	}

	if length > MaxRecordSize {
		return nil, ErrRecordTooLarge
	}

	// 4. Allocate a byte slice of the required length
	payload := make([]byte, length)

	// 5. Read the entire payload
	_, err := io.ReadFull(r, payload)

	// 6. Return payload and error
	if err == io.EOF {
		return nil, io.ErrUnexpectedEOF
	}

	if err != nil {
		return nil, err
	}

	return payload, nil
}
