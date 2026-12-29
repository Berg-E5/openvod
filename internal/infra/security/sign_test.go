package security

import (
	"net/url"
	"strconv"
	"testing"
)

func TestURLSigner(t *testing.T) {
	signer := NewURLSigner("unit-test-secret", 300)
	signed := signer.SignURL("https://cdn.example.com/hls/abc/master.m3u8")

	u, err := url.Parse(signed)
	if err != nil {
		t.Fatalf("parse signed url: %v", err)
	}
	exp, err := strconv.ParseInt(u.Query().Get("exp"), 10, 64)
	if err != nil {
		t.Fatalf("parse exp: %v", err)
	}
	sig := u.Query().Get("sig")
	if !signer.Verify(u.Path, exp, sig) {
		t.Fatal("expected valid signature")
	}
	if signer.Verify("/hls/tampered/master.m3u8", exp, sig) {
		t.Fatal("expected tampered path to fail verification")
	}
}
