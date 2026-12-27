package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// maxBenchFileSize caps the benchmark file so long runs don't fill the disk.
// When the file reaches it, the file is emptied with the timer stopped, so
// every timed write is an append, as in the real log.
const maxBenchFileSize = 256 * 1024 * 1024 // 256 MiB

var benchSizes = []struct {
	name string
	size int
}{
	{"100B", 100},
	{"4KB", 4 * 1024},
	{"1MB", MaxRecordSize},
}

// BenchmarkWriteRecord appends records to a real file, because most of the
// cost is the write system call, which a bytes.Buffer never makes.
func BenchmarkWriteRecord(b *testing.B) {
	for _, bs := range benchSizes {
		b.Run(bs.name, func(b *testing.B) {
			payload := bytes.Repeat([]byte("A"), bs.size)
			recordSize := RecordOverhead + bs.size

			path := filepath.Join(b.TempDir(), "bench.log")
			file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
			if err != nil {
				b.Fatal(err)
			}
			defer file.Close()

			b.ReportAllocs()
			b.SetBytes(int64(recordSize))

			written := 0
			rec := Record{Timestamp: 1_700_000_000_000, Payload: payload}
			for b.Loop() {
				if written+recordSize > maxBenchFileSize {
					b.StopTimer()
					if err := file.Truncate(0); err != nil {
						b.Fatal(err)
					}
					written = 0
					b.StartTimer()
				}

				if err := WriteRecord(file, rec); err != nil {
					b.Fatal(err)
				}
				written += recordSize
				rec.Offset++
			}
		})
	}
}
