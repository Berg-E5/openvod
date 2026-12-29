package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Berg-E5/openvod/internal/config"
)

func TestLocalDriverCRUDAndPathTraversalGuard(t *testing.T) {
	ctx := context.Background()
	drv, err := NewDriver(config.StorageConfig{
		Driver:        "local",
		LocalDir:      t.TempDir(),
		PublicBaseURL: "https://cdn.example.com/media",
	})
	if err != nil {
		t.Fatalf("new local driver: %v", err)
	}
	if drv.Name() != "local" {
		t.Fatalf("unexpected driver name: %s", drv.Name())
	}

	if err := drv.Put(ctx, "posters/2026/a.txt", strings.NewReader("hello-vod"), "text/plain"); err != nil {
		t.Fatalf("put failed: %v", err)
	}
	if got := drv.PublicURL("/posters/2026/a.txt"); got != "https://cdn.example.com/media/posters/2026/a.txt" {
		t.Fatalf("unexpected public url: %s", got)
	}

	rc, err := drv.Open(ctx, "posters/2026/a.txt")
	if err != nil {
		t.Fatalf("open failed: %v", err)
	}
	data, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(data) != "hello-vod" {
		t.Fatalf("unexpected content: %q", string(data))
	}

	// Path traversal must be rejected
	if err := drv.Put(ctx, "../../escape.txt", strings.NewReader("bad"), "text/plain"); err == nil {
		t.Fatalf("expected path traversal error")
	}

	if err := drv.Delete(ctx, "posters/2026/a.txt"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if _, err := drv.Open(ctx, "posters/2026/a.txt"); err == nil {
		t.Fatalf("expected error opening deleted key")
	}
}

func TestS3DriverSigV4PutAndPresign(t *testing.T) {
	var capturedAuth, capturedMethod, capturedPath string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		capturedMethod = r.Method
		capturedPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	s3, err := NewS3Driver(config.StorageConfig{
		Driver: "s3",
		S3: config.S3Config{
			Endpoint:       ts.URL,
			Region:         "us-east-1",
			Bucket:         "vod-bucket",
			AccessKey:      "AKIAEXAMPLE",
			SecretKey:      "SECRETEXAMPLEKEY",
			ForcePathStyle: true,
		},
	})
	if err != nil {
		t.Fatalf("new s3 driver: %v", err)
	}

	if err := s3.Put(context.Background(), "hls/ep1/index.m3u8", strings.NewReader("#EXTM3U"), "application/vnd.apple.mpegurl"); err != nil {
		t.Fatalf("s3 put: %v", err)
	}
	if capturedMethod != http.MethodPut || capturedPath != "/vod-bucket/hls/ep1/index.m3u8" {
		t.Fatalf("unexpected s3 request %s %s", capturedMethod, capturedPath)
	}
	if !strings.HasPrefix(capturedAuth, "AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE/") || !strings.Contains(capturedAuth, "Signature=") {
		t.Fatalf("invalid sigv4 authorization header: %s", capturedAuth)
	}

	signed, err := s3.PresignPut("uploads/demo.mp4", 15*time.Minute)
	if err != nil {
		t.Fatalf("presign put: %v", err)
	}
	if !strings.Contains(signed, "X-Amz-Algorithm=AWS4-HMAC-SHA256") || !strings.Contains(signed, "X-Amz-Signature=") {
		t.Fatalf("invalid presigned url: %s", signed)
	}
}
