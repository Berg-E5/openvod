package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalidToken = errors.New("invalid jwt token")
	ErrExpiredToken = errors.New("jwt token expired")
)

type JWTClaims struct {
	UserID   int64  `json:"uid"`
	Username string `json:"usr"`
	Role     string `json:"role"`
	IssuedAt int64  `json:"iat"`
	Exp      int64  `json:"exp"`
}

type JWTManager struct {
	secret []byte
	ttl    time.Duration
}

func NewJWTManager(secret string, ttl time.Duration) *JWTManager {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &JWTManager{
		secret: []byte(secret),
		ttl:    ttl,
	}
}

func (j *JWTManager) Sign(userID int64, username, role string) (string, int64, error) {
	now := time.Now()
	exp := now.Add(j.ttl).Unix()
	headerJSON := `{"alg":"HS256","typ":"JWT"}`
	claims := JWTClaims{
		UserID:   userID,
		Username: username,
		Role:     role,
		IssuedAt: now.Unix(),
		Exp:      exp,
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", 0, err
	}

	hEnc := base64.RawURLEncoding.EncodeToString([]byte(headerJSON))
	pEnc := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signingInput := hEnc + "." + pEnc

	sig := j.computeSig(signingInput)
	return signingInput + "." + sig, exp, nil
}

func (j *JWTManager) Verify(token string) (*JWTClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}
	signingInput := parts[0] + "." + parts[1]
	expectedSig := j.computeSig(signingInput)
	if !hmac.Equal([]byte(expectedSig), []byte(parts[2])) {
		return nil, ErrInvalidToken
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var claims JWTClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, ErrInvalidToken
	}
	if time.Now().Unix() > claims.Exp {
		return nil, ErrExpiredToken
	}
	return &claims, nil
}

func (j *JWTManager) computeSig(signingInput string) string {
	mac := hmac.New(sha256.New, j.secret)
	_, _ = mac.Write([]byte(signingInput))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
