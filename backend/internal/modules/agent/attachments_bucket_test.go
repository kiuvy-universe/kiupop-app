package agent

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"sync"
	"testing"

	"github.com/kiuvy-universe/kiupop-app/backend/internal/platform/storage"
)

// memBucket is an in-memory storage.Bucket.
type memBucket struct {
	mu   sync.Mutex
	objs map[string][]byte
}

func (m *memBucket) Put(_ context.Context, name string, data []byte, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.objs == nil {
		m.objs = map[string][]byte{}
	}
	m.objs[name] = append([]byte(nil), data...)
	return nil
}

func (m *memBucket) Get(_ context.Context, name string, _ int64) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b, ok := m.objs[name]; ok {
		return b, nil
	}
	return nil, errors.New("not found")
}

func (m *memBucket) Delete(_ context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objs, name)
	return nil
}

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBucketFilesRoundTripAndDelete(t *testing.T) {
	b := &memBucket{}
	f := BucketFiles{Images: storage.BucketImages{B: b}, Docs: storage.BucketDocs{B: b}}
	photo := tinyPNG(t)
	img, err := f.SaveImage(photo)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := f.SaveDoc([]byte("Rosas,15000\n"), "csv")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := f.Read(img); err != nil || !bytes.Equal(got, photo) {
		t.Fatalf("image read: %v", err)
	}
	if got, err := f.Read(doc); err != nil || string(got) != "Rosas,15000\n" {
		t.Fatalf("doc read: %q %v", got, err)
	}
	f.Delete(img)
	f.Delete(doc)
	if _, err := f.Read(img); err == nil {
		t.Error("image survived Delete")
	}
	if _, err := f.Read(doc); err == nil {
		t.Error("doc survived Delete")
	}
	if len(b.objs) != 0 {
		t.Errorf("orphans: %v", b.objs)
	}
}

func TestLocalFilesDelete(t *testing.T) {
	f := LocalFiles{Dir: t.TempDir()}
	img, err := f.SaveImage(tinyPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := f.SaveDoc([]byte("hola"), "csv")
	if err != nil {
		t.Fatal(err)
	}
	f.Delete(img)
	f.Delete(doc)
	if _, err := f.Read(img); err == nil {
		t.Error("image survived Delete")
	}
	if _, err := f.Read(doc); err == nil {
		t.Error("doc survived Delete")
	}
}
