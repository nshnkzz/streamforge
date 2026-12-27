package scratch

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// maxBenchFileSize caps the benchmark file so long runs don't fill the disk.
const maxBenchFileSize = 256 * 1024 * 1024 // 256 MiB

var benchSizes = []struct {
	name string
	size int
}{
	{"100B", 100},
	{"4KB", 4 * 1024},
	{"1MB", MaxRecordSize},
}

func BenchmarkWriteRecordSingle(b *testing.B) {
	benchmarkWrite(b, WriteRecordSingleWrite)
}

func BenchmarkWriteRecordSeparate(b *testing.B) {
	benchmarkWrite(b, WriteRecordSeparateWrite)
}

// benchmarkWrite appends records to a real file, because the cost being
// compared is the system calls, which a bytes.Buffer never makes.
func benchmarkWrite(b *testing.B, write func(io.Writer, []byte) error) {
	for _, bs := range benchSizes {
		b.Run(bs.name, func(b *testing.B) {
			payload := bytes.Repeat([]byte("A"), bs.size)
			recordSize := 4 + bs.size

			file, err := os.Create(filepath.Join(b.TempDir(), "bench.log"))
			if err != nil {
				b.Fatal(err)
			}
			defer file.Close()

			b.ReportAllocs()
			b.SetBytes(int64(recordSize))

			written := 0
			for b.Loop() {
				if written+recordSize > maxBenchFileSize {
					if _, err := file.Seek(0, io.SeekStart); err != nil {
						b.Fatal(err)
					}
					written = 0
				}

				if err := write(file, payload); err != nil {
					b.Fatal(err)
				}
				written += recordSize
			}
		})
	}
}
