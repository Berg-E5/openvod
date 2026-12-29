package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

type URLSigner struct {
	secret []byte
	ttl    time.Duration
}

func NewURLSigner(secret string, ttlSec int64) *URLSigner {
	if ttlSec <= 0 {
		ttlSec = 7200
	}
	return &URLSigner{
		secret: []byte(secret),
		ttl:    time.Duration(ttlSec) * time.Second,
	}
}

// SignURL appends ?exp=<unix>&sig=<hmac> to a media/HLS URL for anti-hotlink edge verification.
func (s *URLSigner) SignURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	exp := time.Now().Add(s.ttl).Unix()
	sig := s.compute(u.Path, exp)
	q := u.Query()
	q.Set("exp", strconv.FormatInt(exp, 10))
	q.Set("sig", sig)
	u.RawQuery = q.Encode()
	return u.String()
}

func (s *URLSigner) Verify(path string, expUnix int64, sig string) bool {
	if time.Now().Unix() > expUnix {
		return false
	}
	expected := s.compute(path, expUnix)
	return hmac.Equal([]byte(expected), []byte(sig))
}

func (s *URLSigner) compute(path string, exp int64) string {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = fmt.Fprintf(mac, "%s:%d", path, exp)
	return hex.EncodeToString(mac.Sum(nil))
}
