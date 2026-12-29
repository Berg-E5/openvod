package collector

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Berg-E5/openvod/internal/infra/storage"
)

// LocalizePoster downloads a remote poster image via the SSRF-safe client, validates image magic bytes,
// stores it in storage.Driver (local or S3/R2), and returns the stable public CDN URL.
func (s *Service) LocalizePoster(ctx context.Context, store storage.Driver, remoteURL string) (string, error) {
	if store == nil {
		return remoteURL, nil
	}
	rawURL := strings.TrimSpace(remoteURL)
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return remoteURL, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return remoteURL, err
	}
	req.Header.Set("User-Agent", "OpenVOD-PosterLocalizer/1.0")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return remoteURL, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return remoteURL, fmt.Errorf("poster status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	if err != nil || len(data) < 32 {
		return remoteURL, fmt.Errorf("poster empty or read failed")
	}

	ct := http.DetectContentType(data)
	var ext string
	switch ct {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	case "image/gif":
		ext = ".gif"
	default:
		return remoteURL, fmt.Errorf("unsupported poster mime type %s", ct)
	}

	sum := sha256.Sum256(data)
	key := "posters/" + hex.EncodeToString(sum[:16]) + ext
	if err := store.Put(ctx, key, bytes.NewReader(data), ct); err != nil {
		return remoteURL, err
	}
	return store.PublicURL(key), nil
}
