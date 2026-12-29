package security

import (
	"testing"
	"time"
)

func TestJWTManagerSignAndVerify(t *testing.T) {
	mgr := NewJWTManager("super-secret-key", time.Hour)
	token, exp, err := mgr.Sign(42, "admin", "super_admin")
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}
	if exp <= time.Now().Unix() {
		t.Fatalf("expected future exp, got %d", exp)
	}

	claims, err := mgr.Verify(token)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	if claims.UserID != 42 || claims.Username != "admin" || claims.Role != "super_admin" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	if _, err := mgr.Verify(token + "tamper"); err == nil {
		t.Fatal("expected tampered token to fail")
	}
}
