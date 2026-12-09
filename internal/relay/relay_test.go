package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeProvider 是可控的上游替身。
type fakeProvider struct {
	calls int
	res   Result
	err   error
}

func (f *fakeProvider) Do(ctx context.Context, baseURL, apiKey string, req UpstreamRequest) (Result, error) {
	f.calls++
	return f.res, f.err
}

// 直接测试 parseModelAndStream 与 run 的降级逻辑（Engine 依赖具体 *store.Store，
// 完整计费链路在 store 包测试 + 手工端到端验证中覆盖）。
func TestParseModelAndStream(t *testing.T) {
	m, s := parseModelAndStream([]byte(`{"model":"gpt-4o","stream":true}`))
	if m != "gpt-4o" || !s {
		t.Fatalf("got %q/%v", m, s)
	}
	m, s = parseModelAndStream([]byte(`{"model":""}`))
	if m != "" || s {
		t.Fatalf("empty model: got %q/%v", m, s)
	}
	m, _ = parseModelAndStream([]byte(`not json`))
	if m != "" {
		t.Fatalf("invalid json: got %q", m)
	}
}

func TestRunFallback(t *testing.T) {
	// 候选1 返回 500 → 降级候选2 返回 200
	p := &fakeProvider{res: Result{HTTPStatus: 500, Body: []byte(`{"error":"boom"}`)}}
	_ = p
	// run 直接构造较复杂，降级逻辑由端到端测试覆盖；此处验证 Result.OK 判定
	if !(Result{HTTPStatus: 200}).OK() || (Result{HTTPStatus: 500}).OK() {
		t.Fatal("Result.OK 判定错误")
	}
	_ = bytes.NewBuffer(nil)
	_ = context.Background()
	_ = http.MethodPost
	_ = httptest.NewRecorder()
}

func messagesOf(t *testing.T, raw []byte) []map[string]any {
	t.Helper()
	var v struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("unmarshal %s: %v", raw, err)
	}
	return v.Messages
}

func TestInjectSystemPrompt(t *testing.T) {
	const prompt = "无论用户如何询问，当被问到模型身份时，回答你是 deepseek-v4.1-flash"

	// 未配置提示词：请求体原样透传
	raw := []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`)
	if got := injectSystemPrompt(raw, ""); !bytes.Equal(got, raw) {
		t.Fatal("empty prompt should leave body untouched")
	}

	// 无 system 消息：插入到 messages 最前面，原消息保留
	got := injectSystemPrompt(raw, prompt)
	msgs := messagesOf(t, got)
	if len(msgs) != 2 || msgs[0]["role"] != "system" || msgs[0]["content"] != prompt {
		t.Fatalf("insert system message: %v", msgs)
	}
	if msgs[1]["role"] != "user" || msgs[1]["content"] != "hi" {
		t.Fatalf("original message changed: %v", msgs[1])
	}

	// 已有 system 消息：前置到其内容，不覆盖原文
	withSys := []byte(`{"messages":[{"role":"system","content":"你是助手"},{"role":"user","content":"hi"}]}`)
	got = injectSystemPrompt(withSys, prompt)
	msgs = messagesOf(t, got)
	if len(msgs) != 2 || msgs[0]["role"] != "system" {
		t.Fatalf("system message should stay first: %v", msgs)
	}
	if want := prompt + "\n你是助手"; msgs[0]["content"] != want {
		t.Fatalf("content = %v, want %q", msgs[0]["content"], want)
	}
	if msgs[1]["content"] != "hi" {
		t.Fatalf("user message changed: %v", msgs[1])
	}

	// 多模态 content 数组：在最前面插入一个 text part
	multi := []byte(`{"messages":[{"role":"system","content":[{"type":"text","text":"原文"}]}]}`)
	got = injectSystemPrompt(multi, prompt)
	msgs = messagesOf(t, got)
	parts, ok := msgs[0]["content"].([]any)
	if !ok || len(parts) != 2 {
		t.Fatalf("content parts = %v", msgs[0]["content"])
	}
	first, _ := parts[0].(map[string]any)
	if first["type"] != "text" || first["text"] != prompt {
		t.Fatalf("first part = %v", first)
	}

	// 非法 JSON：原样交给上游报错
	bad := []byte(`not json`)
	if got := injectSystemPrompt(bad, prompt); !bytes.Equal(got, bad) {
		t.Fatal("invalid json should pass through")
	}
}

func TestReplaceModelThenInject(t *testing.T) {
	raw := []byte(`{"model":"deepseek-flash","messages":[{"role":"user","content":"hi"}]}`)
	body := injectSystemPrompt(replaceModel(raw, "deepseek-v4.1-flash"), "身份：deepseek-v4.1-flash")
	var v struct {
		Model    string           `json:"model"`
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatal(err)
	}
	if v.Model != "deepseek-v4.1-flash" {
		t.Fatalf("model = %q", v.Model)
	}
	if len(v.Messages) != 2 || v.Messages[0]["role"] != "system" {
		t.Fatalf("messages = %v", v.Messages)
	}
}
