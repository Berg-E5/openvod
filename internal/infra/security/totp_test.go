package security

import (
	"strings"
	"testing"
	"time"
)

func TestTOTPGenerateAndValidate(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil || len(secret) < 16 {
		t.Fatalf("GenerateTOTPSecret failed: %v", err)
	}
	uri := BuildTOTPURI("OpenVOD", "admin", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, secret) {
		t.Fatalf("unexpected otpauth uri: %s", uri)
	}

	now := time.Now()
	code, err := GenerateTOTPCode(secret, now)
	if err != nil || len(code) != 6 {
		t.Fatalf("GenerateTOTPCode failed: code=%q err=%v", code, err)
	}
	if !ValidateTOTPCode(secret, code, now) {
		t.Fatal("expected valid TOTP code")
	}
	if ValidateTOTPCode(secret, "000000", now.Add(10*time.Minute)) {
		t.Fatal("expected wrong TOTP code to fail")
	}
}
