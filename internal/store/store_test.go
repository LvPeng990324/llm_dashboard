package store

import (
	"context"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestAPIKeyLifecycle(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	k, err := st.CreateAPIKey(ctx, "day-card", 1000, nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(k.Key) != 3+48 { // sk- + 48 hex
		t.Fatalf("unexpected key format: %s", k.Key)
	}
	if k.Remaining() == nil || *k.Remaining() != 1000 {
		t.Fatalf("remaining = %v, want 1000", k.Remaining())
	}

	// 扣减两次
	for i := 0; i < 2; i++ {
		if _, err := st.ConsumeRequest(ctx, k.Key); err != nil {
			t.Fatalf("consume #%d: %v", i+1, err)
		}
	}
	got, err := st.GetAPIKey(ctx, k.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.UsedCount != 2 || *got.Remaining() != 998 {
		t.Fatalf("used=%d remaining=%d, want 2/998", got.UsedCount, *got.Remaining())
	}

	// 回滚一次
	if err := st.RefundRequest(ctx, k.ID); err != nil {
		t.Fatalf("refund: %v", err)
	}
	got, _ = st.GetAPIKey(ctx, k.ID)
	if got.UsedCount != 1 {
		t.Fatalf("after refund used=%d, want 1", got.UsedCount)
	}

	// 用尽后拒绝
	k3, _ := st.CreateAPIKey(ctx, "two-left", 1, nil)
	if _, err := st.ConsumeRequest(ctx, k3.Key); err != nil {
		t.Fatalf("consume: %v", err)
	}
	if _, err := st.ConsumeRequest(ctx, k3.Key); err != ErrQuotaExhausted {
		t.Fatalf("want ErrQuotaExhausted, got %v", err)
	}
}

func TestConsumeRequestExpiredAndDisabled(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	past := time.Now().Add(-time.Hour)
	ke, err := st.CreateAPIKey(ctx, "expired", 10, &past)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := st.ConsumeRequest(ctx, ke.Key); err != ErrKeyExpired {
		t.Fatalf("want ErrKeyExpired, got %v", err)
	}

	kd, _ := st.CreateAPIKey(ctx, "disabled", 10, nil)
	if err := st.UpdateAPIKey(ctx, kd.ID, kd.Name, 10, nil, false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if _, err := st.ConsumeRequest(ctx, kd.Key); err != ErrKeyDisabled {
		t.Fatalf("want ErrKeyDisabled, got %v", err)
	}

	if _, err := st.ConsumeRequest(ctx, "sk-nonexistent"); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
