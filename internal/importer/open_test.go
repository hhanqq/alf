package importer

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenDataGzipFallback(t *testing.T) {
	plain, packed := t.TempDir(), t.TempDir()
	const content = "A;B\n1;2\n"
	if err := os.WriteFile(filepath.Join(plain, "x.csv"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	gzf, err := os.Create(filepath.Join(packed, "x.csv.gz"))
	if err != nil {
		t.Fatal(err)
	}
	zw := gzip.NewWriter(gzf)
	zw.Write([]byte(content)) //nolint:errcheck
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	gzf.Close()

	r, err := openData(packed, "x.csv")
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	r.Close()
	if err != nil || string(got) != content {
		t.Fatalf("gz content = %q, err %v", got, err)
	}

	// Одинаковые данные — одна контрольная сумма: повторный импорт не запускается из-за формата файла.
	a, err := filesChecksum(plain, "x.csv")
	if err != nil {
		t.Fatal(err)
	}
	b, err := filesChecksum(packed, "x.csv")
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Errorf("checksum differs: %s vs %s", a, b)
	}

	if _, err := openData(t.TempDir(), "x.csv"); err == nil {
		t.Error("missing file must be an error")
	}
}
