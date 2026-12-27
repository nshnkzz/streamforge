package storage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The expected bytes were computed by hand and with a separate CRC-32C
// implementation, not by WriteRecord, so this test pins the on-disk format.
func TestRecordExactBytes(t *testing.T) {
	cases := []struct {
		name string
		rec  Record
		want []byte
	}{
		{
			name: "key",
			rec:  Record{Offset: 7, Timestamp: 1_700_000_000_000, Key: []byte("k"), Payload: []byte("CAT")},
			want: []byte{
				0xD6, 0x74, 0xE0, 0x66, // CRC-32C of everything after it
				0x00, 0x00, 0x00, 0x18, // body length: 20 + 1 + 3 = 24
				0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x07, // offset 7
				0x00, 0x00, 0x01, 0x8B, 0xCF, 0xE5, 0x68, 0x00, // timestamp 1700000000000
				0x00, 0x00, 0x00, 0x01, // key length 1
				0x6B,             // key "k"
				0x43, 0x41, 0x54, // payload "CAT"
			},
		},
		{
			name: "nil_key",
			rec:  Record{Offset: 7, Timestamp: 1_700_000_000_000, Key: nil, Payload: []byte("CAT")},
			want: []byte{
				0x48, 0x62, 0x0F, 0x68,
				0x00, 0x00, 0x00, 0x17, // body length: 20 + 0 + 3 = 23
				0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x07,
				0x00, 0x00, 0x01, 0x8B, 0xCF, 0xE5, 0x68, 0x00,
				0xFF, 0xFF, 0xFF, 0xFF, // key length -1: no key
				0x43, 0x41, 0x54,
			},
		},
		{
			name: "empty_key",
			rec:  Record{Offset: 7, Timestamp: 1_700_000_000_000, Key: []byte{}, Payload: []byte("CAT")},
			want: []byte{
				0x0C, 0xA3, 0x9A, 0xFA,
				0x00, 0x00, 0x00, 0x17,
				0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x07,
				0x00, 0x00, 0x01, 0x8B, 0xCF, 0xE5, 0x68, 0x00,
				0x00, 0x00, 0x00, 0x00, // key length 0: empty key
				0x43, 0x41, 0x54,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := WriteRecord(&buf, tc.rec); err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(buf.Bytes(), tc.want) {
				t.Errorf("encoded bytes mismatch:\n got: % X\nwant: % X", buf.Bytes(), tc.want)
			}
		})
	}
}

// encode returns rec as WriteRecord writes it.
func encode(t testing.TB, rec Record) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteRecord(&buf, rec); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// rawRecord builds a record from its fields with a correct CRC, without
// WriteRecord, so tests can store values WriteRecord would never write.
func rawRecord(bodyLen uint32, keyLen int32, data []byte) []byte {
	b := make([]byte, 28, 28+len(data))
	binary.BigEndian.PutUint32(b[4:8], bodyLen)
	binary.BigEndian.PutUint32(b[24:28], uint32(keyLen))
	b = append(b, data...)
	binary.BigEndian.PutUint32(b[0:4], crc32.Checksum(b[4:], crc32.MakeTable(crc32.Castagnoli)))
	return b
}

func assertRecordEqual(t *testing.T, got, want Record) {
	t.Helper()
	if got.Offset != want.Offset || got.Timestamp != want.Timestamp {
		t.Errorf("got offset %d timestamp %d, want offset %d timestamp %d",
			got.Offset, got.Timestamp, want.Offset, want.Timestamp)
	}
	if (got.Key == nil) != (want.Key == nil) || !bytes.Equal(got.Key, want.Key) {
		t.Errorf("got key %#v, want %#v", got.Key, want.Key)
	}
	if !bytes.Equal(got.Payload, want.Payload) {
		t.Errorf("got payload %q, want %q", got.Payload, want.Payload)
	}
}

func TestRecordRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.log")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	records := []Record{
		{Offset: 0, Timestamp: 1_700_000_000_000, Key: []byte("user-1"), Payload: []byte("Hello")},
		{Offset: 1, Timestamp: 1_700_000_000_001, Key: nil, Payload: []byte("StreamForge")},
		{Offset: 2, Timestamp: 1_700_000_000_002, Key: []byte{}, Payload: []byte("Go")},
		{Offset: 3, Timestamp: -1, Key: []byte("k"), Payload: []byte{}},
		{Offset: ^uint64(0), Timestamp: 0, Key: nil, Payload: []byte{}},
	}

	for _, rec := range records {
		if err := WriteRecord(file, rec); err != nil {
			file.Close()
			t.Fatal(err)
		}
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	file, err = os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	for i, want := range records {
		got, err := ReadRecord(file)
		if err != nil {
			t.Fatalf("record %d: unexpected error: %v", i, err)
		}
		assertRecordEqual(t, got, want)
	}

	if _, err := ReadRecord(file); !errors.Is(err, io.EOF) {
		t.Errorf("expected io.EOF, got %v", err)
	}
}

func TestRecordMaxSize(t *testing.T) {
	want := Record{
		Offset:  42,
		Key:     bytes.Repeat([]byte("K"), 10),
		Payload: bytes.Repeat([]byte("A"), MaxRecordSize-10),
	}

	encoded := encode(t, want)
	if len(encoded) != RecordOverhead+MaxRecordSize {
		t.Errorf("expected %d bytes, got %d", RecordOverhead+MaxRecordSize, len(encoded))
	}

	got, err := ReadRecord(bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("unexpected read error: %v", err)
	}
	assertRecordEqual(t, got, want)
}

func TestWriteRecordTooLarge(t *testing.T) {
	cases := []struct {
		name string
		rec  Record
	}{
		{"payload", Record{Payload: make([]byte, MaxRecordSize+1)}},
		{"key_and_payload", Record{Key: make([]byte, 10), Payload: make([]byte, MaxRecordSize-9)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := &countingWriter{}
			if err := WriteRecord(w, tc.rec); !errors.Is(err, ErrRecordTooLarge) {
				t.Fatalf("expected ErrRecordTooLarge, got %v", err)
			}
			if w.calls != 0 {
				t.Errorf("expected nothing written, got %d Write calls", w.calls)
			}
		})
	}
}

func TestReadRecordTruncated(t *testing.T) {
	want := Record{Offset: 5, Timestamp: 99, Key: []byte("k"), Payload: []byte("GoLang")}
	encoded := encode(t, want) // 28 + 1 + 6 = 35 bytes

	cases := []struct {
		name    string
		size    int
		wantErr error
	}{
		{"empty", 0, io.EOF},
		{"partial_prefix", 3, io.ErrUnexpectedEOF},
		{"prefix_only", 8, io.ErrUnexpectedEOF},
		{"partial_fixed_fields", 20, io.ErrUnexpectedEOF},
		{"partial_payload", 34, io.ErrUnexpectedEOF},
		{"complete", 35, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ReadRecord(bytes.NewReader(encoded[:tc.size]))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
			if tc.wantErr == nil {
				assertRecordEqual(t, got, want)
			}
		})
	}
}

// A body length corrupted to a larger value that is still in range makes the
// reader take bytes from the next record. The CRC must catch it.
func TestReadRecordCorruptedLength(t *testing.T) {
	first := encode(t, Record{Offset: 1, Payload: bytes.Repeat([]byte("a"), 30)})  // body length 50
	second := encode(t, Record{Offset: 2, Payload: bytes.Repeat([]byte("b"), 30)}) // body length 50

	if got := binary.BigEndian.Uint32(first[4:8]); got != 50 {
		t.Fatalf("test setup: expected body length 50, got %d", got)
	}

	corrupt := bytes.Clone(first)
	binary.BigEndian.PutUint32(corrupt[4:8], 60)

	t.Run("followed_by_record", func(t *testing.T) {
		input := append(bytes.Clone(corrupt), second...)
		if _, err := ReadRecord(bytes.NewReader(input)); !errors.Is(err, ErrCorruptRecord) {
			t.Fatalf("expected ErrCorruptRecord, got %v", err)
		}
	})

	t.Run("last_record", func(t *testing.T) {
		if _, err := ReadRecord(bytes.NewReader(corrupt)); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("expected io.ErrUnexpectedEOF, got %v", err)
		}
	})
}

func TestReadRecordZeroTail(t *testing.T) {
	want := Record{Offset: 1, Payload: []byte("data")}
	input := append(encode(t, want), make([]byte, 64)...)
	r := bytes.NewReader(input)

	got, err := ReadRecord(r)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertRecordEqual(t, got, want)

	if _, err := ReadRecord(r); !errors.Is(err, ErrCorruptRecord) {
		t.Fatalf("expected ErrCorruptRecord for zero tail, got %v", err)
	}
}

// An out-of-range body length must be rejected before the body is allocated.
func TestReadRecordBodyLengthOutOfRange(t *testing.T) {
	cases := []struct {
		name    string
		bodyLen uint32
	}{
		{"zero", 0},
		{"below_fixed_fields", 19},
		{"above_max", 20 + MaxRecordSize + 1},
		{"max_uint32", ^uint32(0)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Enough data follows that a reader which trusted the length
			// would allocate and start reading.
			input := rawRecord(tc.bodyLen, noKey, make([]byte, 64))

			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := ReadRecord(bytes.NewReader(input))
			runtime.ReadMemStats(&after)

			if !errors.Is(err, ErrCorruptRecord) {
				t.Fatalf("expected ErrCorruptRecord, got %v", err)
			}
			if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 64*1024 {
				t.Errorf("allocated %d bytes for a rejected record", allocated)
			}
		})
	}
}

// Key lengths WriteRecord never writes, stored with a valid CRC.
func TestReadRecordBadKeyLength(t *testing.T) {
	data := []byte("abcde") // 5 bytes of key and payload

	cases := []struct {
		name   string
		keyLen int32
	}{
		{"below_minus_one", -2},
		{"most_negative", -1 << 31},
		{"longer_than_body", 6},
		{"max_int32", 1<<31 - 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := rawRecord(uint32(20+len(data)), tc.keyLen, data)
			if _, err := ReadRecord(bytes.NewReader(input)); !errors.Is(err, ErrCorruptRecord) {
				t.Fatalf("expected ErrCorruptRecord, got %v", err)
			}
		})
	}

	t.Run("whole_body_is_key", func(t *testing.T) {
		input := rawRecord(uint32(20+len(data)), int32(len(data)), data)
		got, err := ReadRecord(bytes.NewReader(input))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertRecordEqual(t, got, Record{Key: data, Payload: []byte{}})
	})
}

// CRC-32C detects every single-bit error, so no flipped bit may produce a
// record.
func TestReadRecordEveryBitFlipped(t *testing.T) {
	encoded := encode(t, Record{Offset: 7, Timestamp: 1_700_000_000_000, Key: []byte("k"), Payload: []byte("CAT")})

	for i := range len(encoded) * 8 {
		corrupt := bytes.Clone(encoded)
		corrupt[i/8] ^= 1 << (i % 8)

		_, err := ReadRecord(bytes.NewReader(corrupt))
		if !errors.Is(err, ErrCorruptRecord) && !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("bit %d of byte %d flipped: expected ErrCorruptRecord or io.ErrUnexpectedEOF, got %v",
				i%8, i/8, err)
		}
	}
}

// Returning a key must not let an append to it overwrite the payload.
func TestReadRecordKeyAppendKeepsPayload(t *testing.T) {
	got, err := ReadRecord(bytes.NewReader(encode(t, Record{Key: []byte("k"), Payload: []byte("CAT")})))
	if err != nil {
		t.Fatal(err)
	}

	_ = append(got.Key, 'X')

	if !bytes.Equal(got.Payload, []byte("CAT")) {
		t.Errorf("payload changed to %q after appending to key", got.Payload)
	}
}

// failWriter returns the same n and err from every Write call.
type failWriter struct {
	n     int
	err   error
	calls int
}

func (w *failWriter) Write(p []byte) (int, error) {
	w.calls++
	return w.n, w.err
}

func TestWriteRecordWriteFailure(t *testing.T) {
	errWrite := errors.New("write failed")
	rec := Record{Key: []byte("k"), Payload: []byte("CAT")} // 32 bytes

	cases := []struct {
		name    string
		n       int
		err     error
		wantErr error
	}{
		{"write_error", 0, errWrite, errWrite},
		{"short_prefix", 2, nil, io.ErrShortWrite},
		{"short_body", 30, nil, io.ErrShortWrite},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := &failWriter{n: tc.n, err: tc.err}

			if err := WriteRecord(w, rec); !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
			if w.calls != 1 {
				t.Errorf("expected 1 Write call, got %d", w.calls)
			}
		})
	}
}

// countingWriter stores everything written and counts the Write calls.
type countingWriter struct {
	buf   bytes.Buffer
	calls int
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.calls++
	return w.buf.Write(p)
}

// Each record must reach the writer in exactly one Write call, so that a
// process killed between calls can't leave a header without its body.
func TestWriteRecordSingleWriteCall(t *testing.T) {
	cases := []struct {
		name string
		rec  Record
	}{
		{"empty", Record{}},
		{"small", Record{Key: []byte("k"), Payload: []byte("CAT")}},
		{"max_size", Record{Payload: make([]byte, MaxRecordSize)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := &countingWriter{}
			if err := WriteRecord(w, tc.rec); err != nil {
				t.Fatal(err)
			}
			if w.calls != 1 {
				t.Errorf("expected 1 Write call, got %d", w.calls)
			}
		})
	}
}

// ReadRecord must never panic, and any record it accepts must re-encode to
// exactly the bytes it read.
func FuzzReadRecord(f *testing.F) {
	f.Add([]byte{})
	f.Add(make([]byte, 64))
	f.Add(encode(f, Record{Offset: 7, Timestamp: 1_700_000_000_000, Key: []byte("k"), Payload: []byte("CAT")}))
	f.Add(encode(f, Record{Payload: []byte("no key")}))
	f.Add(encode(f, Record{Key: []byte{}}))
	f.Add(rawRecord(25, -2, []byte("abcde")))

	f.Fuzz(func(t *testing.T, input []byte) {
		r := bytes.NewReader(input)
		rec, err := ReadRecord(r)
		if err != nil {
			return
		}

		consumed := len(input) - r.Len()
		var buf bytes.Buffer
		if err := WriteRecord(&buf, rec); err != nil {
			t.Fatalf("re-encoding an accepted record failed: %v", err)
		}
		if !bytes.Equal(buf.Bytes(), input[:consumed]) {
			t.Fatalf("re-encoded record differs:\n read: % X\n  got: % X", input[:consumed], buf.Bytes())
		}
	})
}
