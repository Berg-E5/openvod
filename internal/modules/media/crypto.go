package media

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
)

func generateHLSKey() (keyID string, rawKey []byte, ivHex string, err error) {
	idBytes := make([]byte, 12)
	if _, err = io.ReadFull(rand.Reader, idBytes); err != nil {
		return "", nil, "", err
	}
	rawKey = make([]byte, 16)
	if _, err = io.ReadFull(rand.Reader, rawKey); err != nil {
		return "", nil, "", err
	}
	ivBytes := make([]byte, 16)
	if _, err = io.ReadFull(rand.Reader, ivBytes); err != nil {
		return "", nil, "", err
	}
	return hex.EncodeToString(idBytes), rawKey, hex.EncodeToString(ivBytes), nil
}

func deriveMasterKey(secret string) []byte {
	sum := sha256.Sum256([]byte("openvod-hls-master:" + secret))
	return sum[:]
}

func EncryptKeyCipher(masterSecret string, rawKey []byte) (string, error) {
	block, err := aes.NewCipher(deriveMasterKey(masterSecret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, rawKey, nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func DecryptKeyCipher(masterSecret string, cipherText string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(cipherText)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(deriveMasterKey(masterSecret))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, errors.New("invalid cipher text length")
	}
	nonce, data := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	return gcm.Open(nil, nonce, data, nil)
}
