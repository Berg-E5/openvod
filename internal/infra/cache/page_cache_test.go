package cache

import (
	"context"
	"testing"
	"time"
)

func TestVersionedCacheAndEpochInvalidation(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	if _, ok := GetVersioned(ctx, store, "home"); ok {
		t.Fatalf("expected cache miss initially")
	}

	SetVersioned(ctx, store, "home", `{"hello":"world"}`, 30*time.Second)
	got, ok := GetVersioned(ctx, store, "home")
	if !ok || got != `{"hello":"world"}` {
		t.Fatalf("expected cache hit, got ok=%v val=%q", ok, got)
	}

	BumpEpoch(ctx, store)
	if _, ok := GetVersioned(ctx, store, "home"); ok {
		t.Fatalf("expected cache miss immediately after BumpEpoch")
	}
}
