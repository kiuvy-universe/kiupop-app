package speech

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

type failingTokens struct{}

func (failingTokens) Token() (*oauth2.Token, error) { return nil, errors.New("no credentials") }

func TestInspectContainersAndBadWAV(t *testing.T) {
	webm := append([]byte{0x1A, 0x45, 0xDF, 0xA3}, make([]byte, 100)...)
	if _, err := Inspect(webm, time.Minute); !errors.Is(err, ErrTooShort) {
		t.Errorf("short webm: %v", err)
	}
	if a, err := Inspect(append([]byte{0x1A, 0x45, 0xDF, 0xA3}, make([]byte, 4096)...), time.Minute); err != nil || a.Format != "webm" {
		t.Errorf("webm: %v %+v", err, a.Format)
	}
	if _, err := Inspect(append([]byte("OggS"), make([]byte, 100)...), time.Minute); !errors.Is(err, ErrTooShort) {
		t.Errorf("short ogg: %v", err)
	}
	if a, err := Inspect(append([]byte("OggS"), make([]byte, 4096)...), time.Minute); err != nil || a.Format != "ogg" {
		t.Errorf("ogg: %v %+v", err, a.Format)
	}
	// A WAV whose fmt chunk is not PCM, and one whose fmt chunk is truncated.
	good := wav(16000, time.Second, 6000)
	nonPCM := bytes.Clone(good)
	binary.LittleEndian.PutUint16(nonPCM[20:], 3) // IEEE float
	if _, err := Inspect(nonPCM, time.Minute); !errors.Is(err, ErrUnsupported) {
		t.Errorf("non-PCM: %v", err)
	}
	short := bytes.Clone(good)
	binary.LittleEndian.PutUint32(short[16:], 8)
	if _, err := Inspect(short, time.Minute); !errors.Is(err, ErrUnsupported) {
		t.Errorf("truncated fmt: %v", err)
	}
}

func TestGoogleTokenNetworkAndBadJSON(t *testing.T) {
	a, err := Inspect(wav(16000, time.Second, 6000), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := (Google{Tokens: failingTokens{}}).Transcribe(ctx, a); err == nil {
		t.Error("missing credentials must fail")
	}
	down := Google{Tokens: staticTokens("t"), Endpoint: "http://127.0.0.1:1"}
	if _, err := down.Transcribe(ctx, a); err == nil {
		t.Error("unreachable must fail")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{not json")) }))
	defer srv.Close()
	if _, err := (Google{Tokens: staticTokens("t"), Endpoint: srv.URL}).Transcribe(ctx, a); err == nil {
		t.Error("bad JSON must fail")
	}
	if (Google{}).endpoint() != "https://speech.googleapis.com" {
		t.Error("default endpoint")
	}
}

type staticTokens string

func (s staticTokens) Token() (*oauth2.Token, error) {
	return &oauth2.Token{AccessToken: string(s)}, nil
}
