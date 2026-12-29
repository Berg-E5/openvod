package theme

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var safeIDRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{2,64}$`)

const maxThemeZipExtractBytes = 30 << 20 // 30MB safety cap

// InstallFromZip safely validates and extracts a theme .zip package into themesDir/<theme.id>/.
func (e *Engine) InstallFromZip(r io.ReaderAt, size int64) (*Manifest, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("invalid zip archive: %w", err)
	}

	// Find theme.json either at archive root or inside a single top-level wrapper folder
	var manifestFile *zip.File
	var stripPrefix string
	for _, f := range zr.File {
		name := filepath.ToSlash(strings.TrimPrefix(f.Name, "./"))
		if name == "theme.json" {
			manifestFile = f
			stripPrefix = ""
			break
		}
		if strings.HasSuffix(name, "/theme.json") && strings.Count(name, "/") == 1 {
			manifestFile = f
			stripPrefix = strings.TrimSuffix(name, "theme.json")
			break
		}
	}
	if manifestFile == nil {
		return nil, errors.New("theme zip missing theme.json")
	}

	rc, err := manifestFile.Open()
	if err != nil {
		return nil, err
	}
	rawManifest, err := io.ReadAll(io.LimitReader(rc, 1<<20))
	rc.Close()
	if err != nil {
		return nil, err
	}

	var manifest Manifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		return nil, fmt.Errorf("invalid theme.json: %w", err)
	}
	if !safeIDRe.MatchString(manifest.ID) {
		return nil, fmt.Errorf("invalid theme id %q (allowed: a-zA-Z0-9_-)", manifest.ID)
	}

	destRoot := filepath.Join(e.themesDir, manifest.ID)
	if err := os.RemoveAll(destRoot); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(destRoot, 0o755); err != nil {
		return nil, err
	}

	var totalExtracted int64
	for _, f := range zr.File {
		name := filepath.ToSlash(strings.TrimPrefix(f.Name, "./"))
		if stripPrefix != "" {
			if !strings.HasPrefix(name, stripPrefix) {
				continue
			}
			name = strings.TrimPrefix(name, stripPrefix)
		}
		name = strings.TrimPrefix(name, "/")
		if name == "" || strings.HasPrefix(name, "__MACOSX") {
			continue
		}

		cleanRel := filepath.Clean(filepath.FromSlash(name))
		if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
			return nil, fmt.Errorf("zip-slip path traversal blocked: %s", f.Name)
		}

		targetPath := filepath.Join(destRoot, cleanRel)
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return nil, err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return nil, err
		}
		src, err := f.Open()
		if err != nil {
			return nil, err
		}
		dst, err := os.Create(targetPath)
		if err != nil {
			src.Close()
			return nil, err
		}
		n, copyErr := io.Copy(dst, io.LimitReader(src, maxThemeZipExtractBytes-totalExtracted+1))
		dst.Close()
		src.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		totalExtracted += n
		if totalExtracted > maxThemeZipExtractBytes {
			_ = os.RemoveAll(destRoot)
			return nil, errors.New("theme archive exceeds 30MB uncompressed limit")
		}
	}

	return &manifest, nil
}
