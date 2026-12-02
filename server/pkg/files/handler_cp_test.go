package files

import (
	"io"
	"testing"

	"github.com/mickael-kerjean/filestash/server/pkg/core/coretest"
)

func mustSave(t *testing.T, b *coretest.FakeBackend, path, body string) {
	t.Helper()
	if err := b.Save(path, io.NopCloser(stringReader(body))); err != nil {
		t.Fatalf("seed save %s: %v", path, err)
	}
}

// stringReader yields the whole body in a single Read; test bodies are tiny,
// and FakeBackend.Save drains with io.ReadAll regardless.
type stringReader string

func (s stringReader) Read(p []byte) (int, error) {
	return copy(p, s), io.EOF
}

func readAll(t *testing.T, b *coretest.FakeBackend, path string) string {
	t.Helper()
	r, err := b.Cat(path)
	if err != nil {
		t.Fatalf("cat %s: %v", path, err)
	}
	defer r.Close()
	data, _ := io.ReadAll(r)
	return string(data)
}

func TestCopyTreeSingleFileSameBackend(t *testing.T) {
	b := coretest.NewFakeBackend()
	mustSave(t, b, "/a.txt", "hello")

	if err := copyTree(b, b, "/a.txt", "/copy.txt", 0); err != nil {
		t.Fatalf("copyTree: %v", err)
	}
	if got := readAll(t, b, "/copy.txt"); got != "hello" {
		t.Errorf("copy content = %q, want %q", got, "hello")
	}
	// source is untouched (copy, not move)
	if got := readAll(t, b, "/a.txt"); got != "hello" {
		t.Errorf("source content = %q, want %q", got, "hello")
	}
}

func TestCopyTreeNestedDirSameBackend(t *testing.T) {
	b := coretest.NewFakeBackend()
	mustSave(t, b, "/src/one.txt", "1")
	mustSave(t, b, "/src/sub/two.txt", "2")

	if err := copyTree(b, b, "/src/", "/dst/", 0); err != nil {
		t.Fatalf("copyTree: %v", err)
	}
	if got := readAll(t, b, "/dst/one.txt"); got != "1" {
		t.Errorf("/dst/one.txt = %q, want %q", got, "1")
	}
	if got := readAll(t, b, "/dst/sub/two.txt"); got != "2" {
		t.Errorf("/dst/sub/two.txt = %q, want %q", got, "2")
	}
}

func TestCopyTreeCrossBackend(t *testing.T) {
	src := coretest.NewFakeBackend()
	dst := coretest.NewFakeBackend()
	mustSave(t, src, "/project/readme.md", "docs")
	mustSave(t, src, "/project/nested/data.bin", "bytes")

	if err := copyTree(src, dst, "/project/", "/landing/", 0); err != nil {
		t.Fatalf("copyTree cross-backend: %v", err)
	}
	if got := readAll(t, dst, "/landing/readme.md"); got != "docs" {
		t.Errorf("dst /landing/readme.md = %q, want %q", got, "docs")
	}
	if got := readAll(t, dst, "/landing/nested/data.bin"); got != "bytes" {
		t.Errorf("dst /landing/nested/data.bin = %q, want %q", got, "bytes")
	}
	// nothing leaked back into the source backend
	if _, err := src.Cat("/landing/readme.md"); err == nil {
		t.Errorf("source backend should not contain the destination copy")
	}
}

func TestCopyTreeDepthGuard(t *testing.T) {
	b := coretest.NewFakeBackend()
	mustSave(t, b, "/a.txt", "x")
	if err := copyTree(b, b, "/a.txt", "/b.txt", copyMaxDepth+1); err == nil {
		t.Errorf("expected depth-guard error, got nil")
	}
}
