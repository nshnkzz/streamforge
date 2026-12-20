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

	dir := t.TempDir()

	path := filepath.Join(dir, "test.log")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	payloads := [][]byte{
		[]byte("Hello"),
		[]byte("StreamForge"),
		[]byte("Go"),
		[]byte(""),
	}

	for _, payload := range payloads {
		if err := WriteRecord(file, payload); err != nil {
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

	for i, want := range payloads {
		got, err := ReadRecord(file)
		if err != nil {
			t.Fatalf("record %d: unexpected error: %v", i, err)
		}

		if !bytes.Equal(got, want) {
			t.Errorf("record %d: got %q, want %q", i, got, want)
		}
	}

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
			dir := t.TempDir()
			path := filepath.Join(dir, "truncated.log")

			file, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()

			// Write the original record
			if err := WriteRecord(file, payload); err != nil {
				t.Fatal(err)
			}

			if err := file.Truncate(tc.size); err != nil {
				t.Fatal(err)
			}

			// Reset the cursor
			if _, err := file.Seek(0, io.SeekStart); err != nil {
				t.Fatal(err)
			}

			got, err := ReadRecord(file)

			if !errors.Is(err, tc.wantErr) {
				t.Errorf("expected error %v, got %v",
					tc.wantErr, err)
			}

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

	if err := WriteRecord(&buf, payload); err != nil {
		t.Fatal(err)
	}

	want := []byte{
		0x00, 0x00, 0x00, 0x03,
		0x43, 0x41, 0x54,
	}

	got := buf.Bytes()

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

	reader := bytes.NewReader(encoded)

	got, err := ReadRecord(reader)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []byte("CAT")

	if !bytes.Equal(got, want) {
		t.Errorf("expected payload %q, got %q", want, got)
	}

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
	header := make([]byte, 4)
	binary.BigEndian.PutUint32(header, uint32(MaxRecordSize+1))

	reader := bytes.NewReader(header)

	got, err := ReadRecord(reader)

	if !errors.Is(err, ErrRecordTooLarge) {
		t.Errorf("expected ErrRecordTooLarge, got %v", err)
	}

	if got != nil {
		t.Errorf("expected nil payload, got %q", got)
	}
}

func TestRecordMaxSize(t *testing.T) {
	var buf bytes.Buffer

	payload := bytes.Repeat([]byte("A"), MaxRecordSize)

	if err := WriteRecord(&buf, payload); err != nil {
		t.Fatalf("unexpected write error: %v", err)
	}

	wantSize := MaxRecordSize + 4

	if buf.Len() != wantSize {
		t.Errorf("expected encoded size %d, got %d",
			wantSize, buf.Len())
	}

	// Read the record
	got, err := ReadRecord(&buf)
	if err != nil {
		t.Fatalf("unexpected read error: %v", err)
	}

	if !bytes.Equal(got, payload) {
		t.Errorf("decoded payload does not match original payload")
	}

	_, err = ReadRecord(&buf)

	if !errors.Is(err, io.EOF) {
		t.Errorf("expected io.EOF, got %v", err)
	}
}

type shortPayloadWriter struct {
	calls int
}

func (w *shortPayloadWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == 1 {
		return len(p), nil
	}
	return len(p) / 2, nil
}
func TestPayloadShortWrite(t *testing.T) {
	writer := &shortPayloadWriter{}
	payload := []byte("half writer")
	err := WriteRecord(writer, payload)

	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("Error: expected io.ErrShortWrite got %v", err)
	}

	if writer.calls != 2 {
		t.Fatalf("expected 2 Write calls, got %d", writer.calls)
	}
}

type payloadErrorWriter struct {
	calls int
}

func (w *payloadErrorWriter) Write(p []byte) (int, error) {
	w.calls++

	if w.calls == 1 {
		return len(p), nil
	}

	return 0, errors.New("payload write failed")
}

func TestPayloadWriteError(t *testing.T) {
	writer := &payloadErrorWriter{}

	err := WriteRecord(writer, []byte("hello"))

	if err == nil {
		t.Fatal("expected payload write error")
	}

	if err.Error() != "payload write failed" {
		t.Fatalf("unexpected error: %v", err)
	}
}

type failWriter struct {
	n     int
	err   error
	calls int
}

func (w *failWriter) Write(p []byte) (int, error) {
	w.calls++
	return w.n, w.err
}

func TestHeaderWriteFailure(t *testing.T) {
	errWrite := errors.New("header write failed")

	cases := []struct {
		name    string
		n       int
		err     error
		wantErr error
	}{
		{"write_error", 0, errWrite, errWrite},
		{"short_write", 2, nil, io.ErrShortWrite},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := &failWriter{n: tc.n, err: tc.err}

			err := WriteRecord(w, []byte("hello"))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}

			if w.calls != 1 {
				t.Errorf("expected payload not to be written, got %d Write calls", w.calls)
			}
		})
	}
}

type countingWriter struct {
	buf   bytes.Buffer
	calls int
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.calls++
	return w.buf.Write(p)
}

func TestWriteRecordSingleWriteFailure(t *testing.T) {
	errWrite := errors.New("write failed")

	cases := []struct {
		name      string
		size      int
		n         int
		err       error
		wantErr   error
		wantCalls int
	}{
		{"too_large", MaxRecordSize + 1, 0, nil, ErrRecordTooLarge, 0},
		{"write_error", 5, 0, errWrite, errWrite, 1},
		{"short_write", 5, 6, nil, io.ErrShortWrite, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := &failWriter{n: tc.n, err: tc.err}

			err := WriteRecordSingleWrite(w, make([]byte, tc.size))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}

			if w.calls != tc.wantCalls {
				t.Errorf("expected %d Write calls, got %d", tc.wantCalls, w.calls)
			}
		})
	}
}
func TestWriteRecordWithMode(t *testing.T) {
	modes := []struct {
		name      string
		single    bool
		wantCalls int
	}{
		{"single_write", true, 1},
		{"separate_write", false, 2},
	}

	payloads := []struct {
		name    string
		payload []byte
		header  []byte
	}{
		{"empty", []byte{}, []byte{0x00, 0x00, 0x00, 0x00}},
		{"small", []byte("CAT"), []byte{0x00, 0x00, 0x00, 0x03}},
		{"max_size", bytes.Repeat([]byte("A"), MaxRecordSize), []byte{0x00, 0x10, 0x00, 0x00}},
	}

	for _, mode := range modes {
		for _, tc := range payloads {
			t.Run(mode.name+"/"+tc.name, func(t *testing.T) {
				w := &countingWriter{}

				if err := WriteRecordWithMode(w, tc.payload, mode.single); err != nil {
					t.Fatalf("unexpected write error: %v", err)
				}

				if w.calls != mode.wantCalls {
					t.Errorf("expected %d Write calls, got %d", mode.wantCalls, w.calls)
				}

				want := append(bytes.Clone(tc.header), tc.payload...)
				if !bytes.Equal(w.buf.Bytes(), want) {
					t.Errorf("encoded record mismatch: got %d bytes, want %d bytes",
						w.buf.Len(), len(want))
				}

				got, err := ReadRecord(&w.buf)
				if err != nil {
					t.Fatalf("unexpected read error: %v", err)
				}

				if !bytes.Equal(got, tc.payload) {
					t.Errorf("decoded payload does not match original payload")
				}
			})
		}
	}
}
