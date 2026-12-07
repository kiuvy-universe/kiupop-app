package main

import (
	"testing"

	"github.com/kiuvy-universe/kiupop-app/backend/internal/modules/agent"
	"github.com/kiuvy-universe/kiupop-app/backend/internal/modules/products"
	"github.com/kiuvy-universe/kiupop-app/backend/internal/modules/speech"
	"github.com/kiuvy-universe/kiupop-app/backend/internal/platform/config"
	"github.com/kiuvy-universe/kiupop-app/backend/internal/platform/gcp"
	"github.com/kiuvy-universe/kiupop-app/backend/internal/platform/storage"
)

func TestBackendsLocalByDefault(t *testing.T) {
	cfg := config.Config{UploadDir: t.TempDir(), StorageBackend: "local", SpeechProvider: "disabled"}
	if needsGCP(cfg) {
		t.Fatal("local development needs no Google credentials")
	}
	images, files, stt := backends(cfg, nil)
	if _, ok := images.(products.LocalImages); !ok {
		t.Errorf("images = %T", images)
	}
	if _, ok := files.(agent.LocalFiles); !ok {
		t.Errorf("files = %T", files)
	}
	if _, ok := stt.(speech.Disabled); !ok {
		t.Errorf("speech = %T", stt)
	}
	cfg.SpeechProvider = "dev-echo"
	if _, _, stt = backends(cfg, nil); stt.Provider() != (speech.DevEcho{}).Provider() {
		t.Errorf("dev-echo = %T", stt)
	}
}

func TestBackendsDemoUsesBucketAndGoogle(t *testing.T) {
	cfg := config.Config{StorageBackend: "gcs", GCSBucket: "example-bucket", SpeechProvider: "google",
		SpeechGoogleProject: "sample-proj", SpeechLanguage: "es-CR"}
	if !needsGCP(cfg) {
		t.Fatal("the demo needs Google credentials")
	}
	images, files, stt := backends(cfg, gcp.Static("token"))
	if b, ok := images.(storage.BucketImages); !ok || b.B.(storage.GCS).Bucket != "example-bucket" {
		t.Errorf("images = %#v", images)
	}
	if _, ok := files.(agent.BucketFiles); !ok {
		t.Errorf("files = %T", files)
	}
	if g, ok := stt.(speech.Google); !ok || g.Project != "sample-proj" || g.Language != "es-CR" {
		t.Errorf("speech = %#v", stt)
	}
}

func TestProviderKey(t *testing.T) {
	for in, want := range map[string]string{"google.com": "google", "facebook.com": "facebook", "password": "email", "anonymous": "other"} {
		if got := providerKey(in); got != want {
			t.Errorf("%s → %s, want %s", in, got, want)
		}
	}
}
