package scratch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestRecordRoundTrip(t *testing.T) {

	// 1. Create a temporary directory
	dir := t.TempDir()

	// 2. Create a file inside that directory
	path := filepath.Join(dir, "test.log")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	// 3. Define multiple payloads
	payloads := [][]byte{
		[]byte("Hello"),
		[]byte("StreamForge"),
		[]byte("Go"),
		[]byte(""),
	}
	// 4. Write each payload using WriteRecord
	for _, payload := range payloads {
		if err := WriteRecord(file, payload); err != nil {
			file.Close()
			t.Fatal(err)
		}
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	// 5. Reset the file cursor to the beginning (opening the file also works after close)
	// 6. Read each record using ReadRecord
	file, err = os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	// 7. Compare original and decoded payloads
	for i, want := range payloads {
		got, err := ReadRecord(file)
		if err != nil {
			t.Fatalf("record %d: unexpected error: %v", i, err)
		}

		if !bytes.Equal(got, want) {
			t.Errorf("record %d: got %q, want %q", i, got, want)
		}
	}

	// 8. Verify that the next read returns io.EOF
	_, err = ReadRecord(file)

	if !errors.Is(err, io.EOF) {
		t.Errorf("expected io.EOF, got %v", err)
	}
}

func TestRecordTruncation(t *testing.T) {
	payload := []byte("GoLang")

	cases := []struct {
		name    string
		size    int64
		wantErr error
		want    []byte
	}{
		{
			name:    "empty_file",
			size:    0,
			wantErr: io.EOF,
			want:    nil,
		},
		{
			name:    "partial_header",
			size:    2,
			wantErr: io.ErrUnexpectedEOF,
			want:    nil,
		},
		{
			name:    "missing_payload",
			size:    4,
			wantErr: io.ErrUnexpectedEOF,
			want:    nil,
		},
		{
			name:    "partial_payload",
			size:    7,
			wantErr: io.ErrUnexpectedEOF,
			want:    nil,
		},
		{
			name:    "complete_record",
			size:    10,
			wantErr: nil,
			want:    payload,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 1. Create a fresh temporary directory and file
			dir := t.TempDir()
			path := filepath.Join(dir, "truncated.log")

			file, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()

			// 2. Write the original record
			if err := WriteRecord(file, payload); err != nil {
				t.Fatal(err)
			}

			// 3. Truncate to tc.size
			if err := file.Truncate(tc.size); err != nil {
				t.Fatal(err)
			}

			// 4. Reset the cursor
			if _, err := file.Seek(0, io.SeekStart); err != nil {
				t.Fatal(err)
			}

			// 5. Read the record
			got, err := ReadRecord(file)

			// 6. Compare the actual and expected errors
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("expected error %v, got %v",
					tc.wantErr, err)
			}

			// 7. Verify the returned payload
			if tc.want == nil {
				if got != nil {
					t.Errorf("expected nil payload, got %q", got)
				}
			} else if !bytes.Equal(got, tc.want) {
				t.Errorf("expected payload %q, got %q",
					tc.want, got)
			}
		})
	}
}

func TestRecordBinaryFormat(t *testing.T) {
	var buf bytes.Buffer

	payload := []byte("CAT")

	// 1. Write the record into buf using WriteRecord
	if err := WriteRecord(&buf, payload); err != nil {
		t.Fatal(err)
	}

	// 2. Define the exact expected binary representation
	want := []byte{
		0x00, 0x00, 0x00, 0x03,
		0x43, 0x41, 0x54,
	}

	// 3. Obtain the actual bytes using buf.Bytes()
	got := buf.Bytes()

	// 4. Compare actual and expected bytes
	if !bytes.Equal(got, want) {
		t.Errorf("binary format mismatch:\n got: % X\nwant: % X",
			got, want)
	}
}

func TestRecordBinaryDecode(t *testing.T) {
	encoded := []byte{
		0x00, 0x00, 0x00, 0x03,
		0x43, 0x41, 0x54,
	}

	// 1. Create an io.Reader from encoded
	reader := bytes.NewReader(encoded)

	// 2. Call ReadRecord
	got, err := ReadRecord(reader)

	// 3. Verify no error occurred
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 4. Verify the payload equals "CAT"
	want := []byte("CAT")

	if !bytes.Equal(got, want) {
		t.Errorf("expected payload %q, got %q", want, got)
	}

	// 5. Verify the next read returns io.EOF
	_, err = ReadRecord(reader)

	if !errors.Is(err, io.EOF) {
		t.Errorf("expected io.EOF, got %v", err)
	}
}

func TestWriteRecordTooLarge(t *testing.T) {
	var buf bytes.Buffer

	payload := make([]byte, MaxRecordSize+1)

	err := WriteRecord(&buf, payload)

	if !errors.Is(err, ErrRecordTooLarge) {
		t.Fatalf("expected ErrRecordTooLarge, got %v", err)
	}

	if buf.Len() != 0 {
		t.Errorf("expected no bytes to be written, got %d",
			buf.Len())
	}
}

func TestReadRecordTooLarge(t *testing.T) {
	// 1. Construct a binary header representing
	//    MaxRecordSize + 1
	header := make([]byte, 4)
	binary.BigEndian.PutUint32(header, uint32(MaxRecordSize+1))

	// 2. Create a reader containing only that header
	reader := bytes.NewReader(header)

	// 3. Call ReadRecord
	got, err := ReadRecord(reader)

	// 4. Assert ErrRecordTooLarge
	if !errors.Is(err, ErrRecordTooLarge) {
		t.Errorf("expected ErrRecordTooLarge, got %v", err)
	}

	// 5. Assert that the returned payload is nil
	if got != nil {
		t.Errorf("expected nil payload, got %q", got)
	}
}

func TestRecordMaxSize(t *testing.T) {
	// 1. Create a bytes.Buffer
	var buf bytes.Buffer

	// 2. Create a payload of exactly MaxRecordSize bytes
	payload := bytes.Repeat([]byte("A"), MaxRecordSize)

	// 3. Write the record and assert success
	if err := WriteRecord(&buf, payload); err != nil {
		t.Fatalf("unexpected write error: %v", err)
	}

	// 4. Verify the encoded size is MaxRecordSize + 4
	wantSize := MaxRecordSize + 4

	if buf.Len() != wantSize {
		t.Errorf("expected encoded size %d, got %d",
			wantSize, buf.Len())
	}

	// 5. Read the record and assert success
	got, err := ReadRecord(&buf)
	if err != nil {
		t.Fatalf("unexpected read error: %v", err)
	}

	// 6. Compare original and decoded payloads
	if !bytes.Equal(got, payload) {
		t.Errorf("decoded payload does not match original payload")
	}

	// 7. Verify the next read returns io.EOF
	_, err = ReadRecord(&buf)

	if !errors.Is(err, io.EOF) {
		t.Errorf("expected io.EOF, got %v", err)
	}
}
