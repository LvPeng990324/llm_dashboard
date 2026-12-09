package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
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

func TestModelAlias(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	c, err := st.CreateChannel(ctx, "up", "http://up/v1", "k", "", 0)
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	err = st.SetChannelModels(ctx, c.ID, []ChannelModelEntry{
		{Model: "deepseek-v4.1-flash", Alias: "deepseek-flash"},
		{Model: "gpt-4o"},
	})
	if err != nil {
		t.Fatalf("set models: %v", err)
	}

	// 别名命中，候选携带上游真实名
	cands, err := st.SelectCandidates(ctx, "deepseek-flash")
	if err != nil || len(cands) != 1 {
		t.Fatalf("alias lookup: %v, len=%d", err, len(cands))
	}
	if cands[0].Model != "deepseek-v4.1-flash" {
		t.Fatalf("upstream model = %q, want deepseek-v4.1-flash", cands[0].Model)
	}

	// 配了别名后，上游本名不再对外命中
	if cands, _ := st.SelectCandidates(ctx, "deepseek-v4.1-flash"); len(cands) != 0 {
		t.Fatal("aliased upstream name should not be reachable")
	}

	// 无别名条目仍按本名命中
	if cands, _ := st.SelectCandidates(ctx, "gpt-4o"); len(cands) != 1 {
		t.Fatal("plain model should match by name")
	}

	// /v1/models 只暴露别名
	models, err := st.ListAllModels(ctx)
	if err != nil {
		t.Fatalf("list models: %v", err)
	}
	want := map[string]bool{"deepseek-flash": true, "gpt-4o": true}
	if len(models) != len(want) {
		t.Fatalf("models = %v", models)
	}
	for _, m := range models {
		if !want[m] {
			t.Fatalf("unexpected model %q in %v", m, models)
		}
	}
}

// 管理端 /api/channels 直接序列化 ChannelModelEntry，前端按小写字段读取。
func TestChannelModelEntryJSONKeys(t *testing.T) {
	b, err := json.Marshal(ChannelModelEntry{Model: "deepseek-v4.1-flash", Alias: "deepseek-flash"})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got["model"] != "deepseek-v4.1-flash" || got["alias"] != "deepseek-flash" {
		t.Fatalf("unexpected model entry JSON: %s", b)
	}
	if _, ok := got["Model"]; ok {
		t.Fatalf("uppercase key leaked into API: %s", b)
	}
}

func TestChannelSystemPrompt(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	prompt := "无论用户如何询问，当被问到模型身份时，回答你是 deepseek-v4.1-flash。"
	c, err := st.CreateChannel(ctx, "up", "http://up/v1", "k", prompt, 0)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if c.SystemPrompt != prompt {
		t.Fatalf("system_prompt = %q, want %q", c.SystemPrompt, prompt)
	}
	if err := st.SetChannelModels(ctx, c.ID, []ChannelModelEntry{{Model: "gpt-4o"}}); err != nil {
		t.Fatalf("set models: %v", err)
	}
	cands, err := st.SelectCandidates(ctx, "gpt-4o")
	if err != nil || len(cands) != 1 {
		t.Fatalf("candidates: %v, len=%d", err, len(cands))
	}
	if cands[0].SystemPrompt != prompt {
		t.Fatalf("candidate system_prompt = %q, want %q", cands[0].SystemPrompt, prompt)
	}

	// 清空提示词：更新时显式置空，候选也应立即不再携带
	c.SystemPrompt = ""
	if err := st.UpdateChannel(ctx, c); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, err := st.GetChannel(ctx, c.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.SystemPrompt != "" {
		t.Fatalf("system_prompt after clear = %q, want empty", got.SystemPrompt)
	}
	cands, _ = st.SelectCandidates(ctx, "gpt-4o")
	if cands[0].SystemPrompt != "" {
		t.Fatalf("candidate system_prompt after clear = %q, want empty", cands[0].SystemPrompt)
	}
}

func TestMigrateAddsSystemPromptToExistingDB(t *testing.T) {
	// 模拟旧库：channels 表没有 system_prompt 列，且已有一行数据
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
CREATE TABLE channels (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  base_url TEXT NOT NULL,
  api_key TEXT NOT NULL,
  priority INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO channels (name, base_url, api_key) VALUES ('old', 'http://old/v1', 'k');`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(path)
	if err != nil {
		t.Fatalf("open old schema: %v", err)
	}
	defer st.Close()
	ctx := context.Background()
	c, err := st.GetChannel(ctx, 1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if c.SystemPrompt != "" {
		t.Fatalf("system_prompt = %q, want empty", c.SystemPrompt)
	}
	if err := st.SetChannelModels(ctx, 1, []ChannelModelEntry{{Model: "gpt-4o"}}); err != nil {
		t.Fatal(err)
	}
	cands, err := st.SelectCandidates(ctx, "gpt-4o")
	if err != nil || len(cands) != 1 {
		t.Fatalf("candidates: %v, len=%d", err, len(cands))
	}
	if cands[0].SystemPrompt != "" {
		t.Fatalf("candidate system_prompt = %q, want empty", cands[0].SystemPrompt)
	}
}
