package demo

import (
	"bytes"
	"embed"
	"io"
)

// Demo store artwork is embedded in the binary so the storefront looks the same
// in every environment without uploading anything to a bucket. Licences:
//   - b1 (rosas) and b2 (girasoles): created by Kiuvy for the sample store.
//   - b3 (tulipanes): Unsplash, Artiom Vallat (Unsplash License).
//   - b4 (bombones): Unsplash, Hrushi Chavhan (Unsplash License).
//   - a1 (logo): original SVG drawn for KiuPop; a2 (cover): collage of b1–b3.
//
//go:embed assets/*
var assets embed.FS

// Fixed image keys (valid v4 UUID keys, so they pass storage.ValidKey).
const (
	LogoKey      = "6b0d7c3e-0a01-4c0d-8e00-0000000000a1.png"
	CoverKey     = "6b0d7c3e-0a02-4c0d-8e00-0000000000a2.jpg"
	rosasKey     = "6b0d7c3e-0b01-4c0d-8e00-0000000000b1.jpg"
	girasolesKey = "6b0d7c3e-0b02-4c0d-8e00-0000000000b2.jpg"
	tulipanesKey = "6b0d7c3e-0b03-4c0d-8e00-0000000000b3.jpg"
	bombonesKey  = "6b0d7c3e-0b04-4c0d-8e00-0000000000b4.jpg"
)

// ImageStore mirrors products.ImageStore (kept local to avoid an import cycle).
type ImageStore interface {
	Save(data []byte) (string, error)
	Open(key string) (io.ReadSeekCloser, error)
	Delete(key string)
}

// Images serves the embedded demo artwork and delegates everything else.
type Images struct{ Next ImageStore }

// Save implements ImageStore.
func (i Images) Save(data []byte) (string, error) { return i.Next.Save(data) }

// Open implements ImageStore: embedded demo keys first, then the real store.
func (i Images) Open(key string) (io.ReadSeekCloser, error) {
	if data, err := assets.ReadFile("assets/" + key); err == nil {
		return nopSeekCloser{bytes.NewReader(data)}, nil
	}
	return i.Next.Open(key)
}

// Delete implements ImageStore; embedded artwork can never be deleted.
func (i Images) Delete(key string) {
	if _, err := assets.ReadFile("assets/" + key); err == nil {
		return
	}
	i.Next.Delete(key)
}

type nopSeekCloser struct{ *bytes.Reader }

func (nopSeekCloser) Close() error { return nil }
