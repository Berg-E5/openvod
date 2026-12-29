package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Berg-E5/openvod/internal/config"
)

// Driver abstracts local filesystem and S3-compatible object storages (R2, MinIO, OSS, COS).
type Driver interface {
	Name() string
	Put(ctx context.Context, key string, r io.Reader, contentType string) error
	PutFile(ctx context.Context, key string, localPath string, contentType string) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	DeletePrefix(ctx context.Context, prefix string) error
	PublicURL(key string) string
	LocalPath(key string) (string, bool)
}

type LocalDriver struct {
	rootDir       string
	publicBaseURL string
}

func NewDriver(cfg config.StorageConfig) (Driver, error) {
	switch strings.ToLower(cfg.Driver) {
	case "", "local":
		if err := os.MkdirAll(cfg.LocalDir, 0o755); err != nil {
			return nil, fmt.Errorf("init local storage dir: %w", err)
		}
		return &LocalDriver{
			rootDir:       cfg.LocalDir,
			publicBaseURL: strings.TrimRight(cfg.PublicBaseURL, "/"),
		}, nil
	case "s3", "r2", "oss":
		return NewS3Driver(cfg)
	default:
		return nil, fmt.Errorf("unsupported storage driver %q", cfg.Driver)
	}
}

func (d *LocalDriver) Name() string { return "local" }

func (d *LocalDriver) resolveSafePath(key string) (string, error) {
	clean := filepath.Clean(strings.TrimPrefix(filepath.ToSlash(key), "/"))
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", fmt.Errorf("invalid storage key path traversal: %s", key)
	}
	return filepath.Join(d.rootDir, filepath.FromSlash(clean)), nil
}

func (d *LocalDriver) LocalPath(key string) (string, bool) {
	p, err := d.resolveSafePath(key)
	if err != nil {
		return "", false
	}
	return p, true
}

func (d *LocalDriver) Put(_ context.Context, key string, r io.Reader, _ string) error {
	fullPath, err := d.resolveSafePath(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(fullPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r)
	return err
}

func (d *LocalDriver) PutFile(ctx context.Context, key string, localPath string, contentType string) error {
	src, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer src.Close()
	return d.Put(ctx, key, src, contentType)
}

func (d *LocalDriver) Open(_ context.Context, key string) (io.ReadCloser, error) {
	fullPath, err := d.resolveSafePath(key)
	if err != nil {
		return nil, err
	}
	return os.Open(fullPath)
}

func (d *LocalDriver) Delete(_ context.Context, key string) error {
	fullPath, err := d.resolveSafePath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (d *LocalDriver) DeletePrefix(_ context.Context, prefix string) error {
	fullPath, err := d.resolveSafePath(prefix)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(fullPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (d *LocalDriver) PublicURL(key string) string {
	clean := strings.TrimPrefix(filepath.ToSlash(key), "/")
	return d.publicBaseURL + "/" + clean
}
