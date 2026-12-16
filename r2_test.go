package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func testR2Config(t *testing.T, endpoint string) Config {
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_DEFAULT_PROFILE", "")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", os.DevNull)
	return Config{
		R2Endpoint:      endpoint,
		R2AccessKey:     "test-key",
		R2SecretKey:     "test-secret",
		R2Region:        "auto",
		R2Bucket:        "images",
		R2PublicBaseURL: "https://cdn.example.com",
	}
}

func TestNewR2ClientWithLoneQuoteInSharedConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(configPath, []byte("[default]\nregion = '\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", configPath)

	if _, err := NewR2Client(testR2Config(t, "https://r2.example.com")); err != nil {
		t.Fatalf("initialize R2 with an explicit region: %v", err)
	}
}

func TestR2UploadRetriesThrottledScreenshot(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/images/screenshots/one.png" {
			t.Errorf("unexpected upload: %s %s", r.Method, r.URL.Path)
		}
		if !strings.Contains(r.Header.Get("Authorization"), "Credential=test-key/") {
			t.Error("upload was not signed with the configured credentials")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != "image data" || r.Header.Get("Content-Type") != "image/png" {
			t.Error("expected the original screenshot and content type on every attempt")
		}
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	defer server.Close()

	t.Setenv("AWS_CONFIG_FILE", os.DevNull)
	t.Setenv("AWS_MAX_ATTEMPTS", "2")
	client, err := NewR2Client(testR2Config(t, server.URL))
	if err != nil {
		t.Fatal(err)
	}
	url, err := client.Upload(t.Context(), "screenshots/one.png", []byte("image data"), "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("upload attempts = %d, want 2", attempts.Load())
	}
	if url != "https://cdn.example.com/screenshots/one.png" {
		t.Fatalf("unexpected public URL: %s", url)
	}
}
