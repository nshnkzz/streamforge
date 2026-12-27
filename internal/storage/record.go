package storage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
)

// On-disk record layout (big-endian), described in docs/design.md:
//
//	crc | body length | offset | timestamp | key length | key | payload
//
// The CRC covers everything after it. The body length counts the offset,
// timestamp, key length, key and payload.
const (
	prefixSize    = 4 + 4     // CRC, body length
	bodyFixedSize = 8 + 8 + 4 // offset, timestamp, key length

	RecordOverhead = prefixSize + bodyFixedSize
	MaxRecordSize  = 1024 * 1024 // 1 MiB
	maxBodySize    = bodyFixedSize + MaxRecordSize

	noKey = -1
)

var (
	ErrRecordTooLarge = errors.New("record too large")
	ErrCorruptRecord  = errors.New("corrupt record")
)

var crcTable = crc32.MakeTable(crc32.Castagnoli)

type Record struct {
	Offset    uint64
	Timestamp int64
	Key       []byte // nil means no key; []byte{} is an empty key
	Payload   []byte
}

func WriteRecord(w io.Writer, rec Record) error {
	keyLen, payloadLen := len(rec.Key), len(rec.Payload)
	if keyLen+payloadLen > MaxRecordSize {
		return ErrRecordTooLarge
	}

	bodyLen := bodyFixedSize + keyLen + payloadLen
	buf := make([]byte, prefixSize+bodyLen)

	binary.BigEndian.PutUint32(buf[4:8], uint32(bodyLen))
	binary.BigEndian.PutUint64(buf[8:16], rec.Offset)
	binary.BigEndian.PutUint64(buf[16:24], uint64(rec.Timestamp))

	storedKeyLen := int32(noKey)
	if rec.Key != nil {
		storedKeyLen = int32(keyLen)
	}
	binary.BigEndian.PutUint32(buf[24:28], uint32(storedKeyLen))

	n := copy(buf[RecordOverhead:], rec.Key)
	copy(buf[RecordOverhead+n:], rec.Payload)

	binary.BigEndian.PutUint32(buf[0:4], crc32.Checksum(buf[4:], crcTable))

	written, err := w.Write(buf)
	if err != nil {
		return fmt.Errorf("write record: %w", err)
	}

	if written != len(buf) {
		return io.ErrShortWrite
	}

	return nil
}

func ReadRecord(r io.Reader) (Record, error) {
	var prefix [prefixSize]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return Record{}, err
	}

	storedCRC := binary.BigEndian.Uint32(prefix[0:4])
	bodyLen := binary.BigEndian.Uint32(prefix[4:8])

	if bodyLen < bodyFixedSize || bodyLen > maxBodySize {
		return Record{}, fmt.Errorf("%w: body length %d", ErrCorruptRecord, bodyLen)
	}

	body := make([]byte, bodyLen)
	if _, err := io.ReadFull(r, body); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return Record{}, err
	}

	crc := crc32.Update(crc32.Checksum(prefix[4:8], crcTable), crcTable, body)
	if crc != storedCRC {
		return Record{}, fmt.Errorf("%w: CRC mismatch", ErrCorruptRecord)
	}

	keyLen := int32(binary.BigEndian.Uint32(body[16:20]))
	data := body[bodyFixedSize:]

	if keyLen < noKey || int64(keyLen) > int64(len(data)) {
		return Record{}, fmt.Errorf("%w: key length %d", ErrCorruptRecord, keyLen)
	}

	rec := Record{
		Offset:    binary.BigEndian.Uint64(body[0:8]),
		Timestamp: int64(binary.BigEndian.Uint64(body[8:16])),
	}

	if keyLen != noKey {
		// The full slice expression stops an append to Key fromoverwriting Payload.
		rec.Key = data[:keyLen:keyLen]
		data = data[keyLen:]
	}
	rec.Payload = data

	return rec, nil
}
