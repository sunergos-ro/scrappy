package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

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

	t.Setenv("AWS_MAX_ATTEMPTS", "2")
	client, err := NewR2Client(Config{
		R2Endpoint:      server.URL,
		R2AccessKey:     "test-key",
		R2SecretKey:     "test-secret",
		R2Region:        "auto",
		R2Bucket:        "images",
		R2PublicBaseURL: "https://cdn.example.com",
	})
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
