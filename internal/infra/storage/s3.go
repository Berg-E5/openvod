package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/config"
)

// S3Driver implements lightweight zero-dependency AWS Signature V4 storage
// compatible with Cloudflare R2, MinIO, AWS S3, Aliyun OSS, and Tencent COS.
type S3Driver struct {
	endpoint       string
	region         string
	bucket         string
	accessKey      string
	secretKey      string
	publicBaseURL  string
	forcePathStyle bool
	httpClient     *http.Client
}

func NewS3Driver(cfg config.StorageConfig) (*S3Driver, error) {
	if cfg.S3.Endpoint == "" || cfg.S3.Bucket == "" || cfg.S3.AccessKey == "" || cfg.S3.SecretKey == "" {
		return nil, fmt.Errorf("s3 storage requires endpoint, bucket, access_key and secret_key")
	}
	region := cfg.S3.Region
	if region == "" {
		region = "auto"
	}
	pub := strings.TrimRight(cfg.PublicBaseURL, "/")
	if pub == "" {
		pub = strings.TrimRight(cfg.S3.Endpoint, "/") + "/" + cfg.S3.Bucket
	}
	return &S3Driver{
		endpoint:       strings.TrimRight(cfg.S3.Endpoint, "/"),
		region:         region,
		bucket:         cfg.S3.Bucket,
		accessKey:      cfg.S3.AccessKey,
		secretKey:      cfg.S3.SecretKey,
		publicBaseURL:  pub,
		forcePathStyle: cfg.S3.ForcePathStyle,
		httpClient:     &http.Client{Timeout: 5 * time.Minute},
	}, nil
}

func (d *S3Driver) Name() string               { return "s3" }
func (d *S3Driver) LocalPath(_ string) (string, bool) { return "", false }

func (d *S3Driver) objectURL(key string) string {
	clean := strings.TrimPrefix(filepath.ToSlash(key), "/")
	return d.endpoint + "/" + d.bucket + "/" + clean
}

func (d *S3Driver) PublicURL(key string) string {
	clean := strings.TrimPrefix(filepath.ToSlash(key), "/")
	return d.publicBaseURL + "/" + clean
}

func (d *S3Driver) Put(ctx context.Context, key string, r io.Reader, contentType string) error {
	payload, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, d.objectURL(key), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	req.Header.Set("Content-Type", contentType)
	d.signV4(req, sha256Hex(payload))

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("s3 put %s failed (%d): %s", key, resp.StatusCode, string(b))
	}
	return nil
}

func (d *S3Driver) PutFile(ctx context.Context, key string, localPath string, contentType string) error {
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return d.Put(ctx, key, f, contentType)
}

func (d *S3Driver) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.objectURL(key), nil)
	if err != nil {
		return nil, err
	}
	d.signV4(req, sha256Hex(nil))
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, fmt.Errorf("s3 get %s failed (%d)", key, resp.StatusCode)
	}
	return resp.Body, nil
}

func (d *S3Driver) Delete(ctx context.Context, key string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, d.objectURL(key), nil)
	if err != nil {
		return err
	}
	d.signV4(req, sha256Hex(nil))
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func (d *S3Driver) DeletePrefix(ctx context.Context, prefix string) error {
	return d.Delete(ctx, prefix)
}

// PresignPut generates a short-lived SigV4 presigned PUT URL for direct browser-to-S3/R2 uploads.
func (d *S3Driver) PresignPut(key string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	u, err := url.Parse(d.objectURL(key))
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, d.region)

	q := url.Values{}
	q.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	q.Set("X-Amz-Credential", d.accessKey+"/"+scope)
	q.Set("X-Amz-Date", amzDate)
	q.Set("X-Amz-Expires", fmt.Sprintf("%d", int(ttl.Seconds())))
	q.Set("X-Amz-SignedHeaders", "host")
	canonicalQuery := q.Encode()

	canonicalReq := strings.Join([]string{
		http.MethodPut,
		u.EscapedPath(),
		canonicalQuery,
		"host:" + u.Host + "\n",
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalReq)),
	}, "\n")

	sigKey := d.deriveSigningKey(dateStamp)
	sig := hex.EncodeToString(hmacSHA256(sigKey, stringToSign))
	u.RawQuery = canonicalQuery + "&X-Amz-Signature=" + sig
	return u.String(), nil
}

func (d *S3Driver) signV4(req *http.Request, payloadHash string) {
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, d.region)

	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n",
		req.URL.Host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"

	canonicalReq := strings.Join([]string{
		req.Method,
		req.URL.EscapedPath(),
		req.URL.RawQuery,
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalReq)),
	}, "\n")

	sigKey := d.deriveSigningKey(dateStamp)
	sig := hex.EncodeToString(hmacSHA256(sigKey, stringToSign))
	auth := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		d.accessKey, scope, signedHeaders, sig)
	req.Header.Set("Authorization", auth)
}

func (d *S3Driver) deriveSigningKey(dateStamp string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+d.secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, d.region)
	kService := hmacSHA256(kRegion, "s3")
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	_, _ = m.Write([]byte(data))
	return m.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
