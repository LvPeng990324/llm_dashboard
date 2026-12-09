package relay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"llmrelay/internal/auth"
	"llmrelay/internal/httpx"
	"llmrelay/internal/store"
)

// Engine 处理 /v1 下的转发请求：鉴权 → 计费扣减 → 模型路由 → 上游调用（失败降级）。
type Engine struct {
	store *store.Store
	prov  Provider
}

// Provider 抽象上游调用，便于测试替身。
type Provider interface {
	Do(ctx context.Context, baseURL, apiKey string, req UpstreamRequest) (Result, error)
}

// UpstreamRequest 是一次上游调用的输入。
type UpstreamRequest struct {
	Method string // 如 POST
	Path   string // 如 /chat/completions
	Body   []byte
	Stream bool
}

// Result 承载上游 HTTP 层结果；传输层失败通过 error 返回。
type Result struct {
	HTTPStatus int
	Header     http.Header
	Body       []byte
	Stream     io.ReadCloser
}

func (r Result) OK() bool { return r.HTTPStatus >= 200 && r.HTTPStatus < 300 }

func NewEngine(st *store.Store, p Provider) *Engine {
	return &Engine{store: st, prov: p}
}

const logWriteTimeout = 5 * time.Second

func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(b[:])
}

// ChatCompletions 处理 POST /v1/chat/completions。
func (e *Engine) ChatCompletions(w http.ResponseWriter, r *http.Request) {
	key := auth.KeyFrom(r.Context())
	if key == nil {
		httpx.OpenAIError(w, http.StatusUnauthorized, "missing bearer token")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, httpx.MaxRequestBodyBytes))
	if err != nil {
		httpx.OpenAIError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	model, stream := parseModelAndStream(raw)
	if model == "" {
		httpx.OpenAIError(w, http.StatusBadRequest, "invalid request: model is required")
		return
	}

	// 计费：每次请求扣减一次额度（进入转发前先扣）。
	if _, err := e.store.ConsumeRequest(r.Context(), key.Key); err != nil {
		e.billingError(w, err)
		return
	}

	candidates, err := e.store.SelectCandidates(r.Context(), model)
	if err != nil {
		httpx.InternalOpenAIError(w, err)
		return
	}
	// 无可用渠道：本次不收费，回滚扣减。
	if len(candidates) == 0 {
		e.refund(r.Context(), key.ID)
		httpx.OpenAIError(w, http.StatusServiceUnavailable, "no available model: "+model)
		return
	}

	e.run(w, r, key, model, stream, raw, candidates)
}

// billingError 把扣减失败翻译成 OpenAI 风格错误。
func (e *Engine) billingError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.OpenAIError(w, http.StatusUnauthorized, "invalid token")
	case errors.Is(err, store.ErrKeyDisabled):
		httpx.OpenAIError(w, http.StatusForbidden, "api key disabled")
	case errors.Is(err, store.ErrKeyExpired):
		httpx.OpenAIError(w, http.StatusForbidden, "api key expired")
	case errors.Is(err, store.ErrQuotaExhausted):
		httpx.OpenAIError(w, http.StatusForbidden, "request quota exhausted")
	default:
		httpx.InternalOpenAIError(w, err)
	}
}

// refund 回滚一次扣减（无可用渠道等平台侧原因不收费）。
func (e *Engine) refund(ctx context.Context, keyID int64) {
	rctx, cancel := context.WithTimeout(context.Background(), logWriteTimeout)
	defer cancel()
	if err := e.store.RefundRequest(rctx, keyID); err != nil {
		_ = err // 回滚失败只影响计费精度，不影响响应
	}
}

// run 依次尝试候选渠道：传输错误 / 429 / 5xx 降级下一候选，其余 4xx 原样透传。
// 下游请求的模型名可能命中别名，发给上游前替换为候选的真实模型名。
func (e *Engine) run(w http.ResponseWriter, r *http.Request, key *store.APIKey, model string, stream bool, raw []byte, candidates []store.ChannelModel) {
	requestID := newRequestID()
	var failures []string
	for i, cand := range candidates {
		start := time.Now()
		body := replaceModel(raw, cand.Model)
		body = injectSystemPrompt(body, cand.SystemPrompt)
		res, err := e.prov.Do(r.Context(), cand.BaseURL, cand.APIKey, UpstreamRequest{
			Method: http.MethodPost, Path: "/chat/completions", Body: body, Stream: stream,
		})
		if err != nil {
			failures = append(failures, cand.ChannelName+": "+err.Error())
			e.writeLog(r.Context(), requestID, key, model, stream, i, false, nil, err.Error(), time.Since(start))
			if r.Context().Err() != nil {
				return // 客户端已断开，不再降级
			}
			continue
		}
		if res.OK() {
			if stream {
				streamErr := StreamProxy(r.Context(), w, res.Stream)
				status := streamErr == nil
				msg := ""
				if !status {
					msg = "stream error: " + streamErr.Error()
				}
				e.writeLog(r.Context(), requestID, key, model, stream, i, status, &res.HTTPStatus, msg, time.Since(start))
				return
			}
			writeBody(w, res)
			e.writeLog(r.Context(), requestID, key, model, stream, i, true, &res.HTTPStatus, "", time.Since(start))
			return
		}
		// 429 / 5xx 降级；其余 4xx 原样透传
		if res.HTTPStatus == http.StatusTooManyRequests || res.HTTPStatus >= 500 {
			failures = append(failures, cand.ChannelName+": upstream "+itoa(res.HTTPStatus))
			e.writeLog(r.Context(), requestID, key, model, stream, i, false, &res.HTTPStatus, "upstream "+itoa(res.HTTPStatus), time.Since(start))
			continue
		}
		writeBody(w, res)
		e.writeLog(r.Context(), requestID, key, model, stream, i, false, &res.HTTPStatus, "upstream "+itoa(res.HTTPStatus)+" (not retryable)", time.Since(start))
		return
	}
	httpx.OpenAIError(w, http.StatusServiceUnavailable, "all channels failed: "+join(failures))
}

func writeBody(w http.ResponseWriter, res Result) {
	ct := res.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/json"
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(res.HTTPStatus)
	w.Write(res.Body)
}

// Models 处理 GET /v1/models：返回全部可用模型名。
func (e *Engine) Models(w http.ResponseWriter, r *http.Request) {
	models, err := e.store.ListAllModels(r.Context())
	if err != nil {
		httpx.InternalOpenAIError(w, err)
		return
	}
	data := make([]map[string]any, 0, len(models))
	for _, m := range models {
		data = append(data, map[string]any{"id": m, "object": "model", "owned_by": "llmrelay"})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

func (e *Engine) writeLog(ctx context.Context, requestID string, key *store.APIKey, model string, stream bool, attempt int, ok bool, httpStatus *int, errMsg string, latency time.Duration) {
	lctx, cancel := context.WithTimeout(context.Background(), logWriteTimeout)
	defer cancel()
	status := "failed"
	if ok {
		status = "success"
	}
	l := store.RequestLog{
		RequestID:  requestID,
		KeyID:      &key.ID,
		KeyName:    key.Name,
		Model:      model,
		Stream:     stream,
		Status:     status,
		HTTPStatus: httpStatus,
		Error:      errMsg,
		LatencyMS:  latency.Milliseconds(),
		CreatedAt:  time.Now().UTC(),
	}
	if err := e.store.InsertRequestLog(lctx, l); err != nil {
		// 日志落库失败不影响响应
		_ = err
	}
}

// parseModelAndStream 从请求体提取 model 与 stream 字段。
func parseModelAndStream(raw []byte) (string, bool) {
	var v struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return "", false
	}
	return v.Model, v.Stream
}

// replaceModel 把请求体里的 model 字段替换为上游真实模型名，其余字段原样保留。
// 解析失败时原样返回，让上游去报请求格式错误。
func replaceModel(raw []byte, upstreamModel string) []byte {
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		return raw
	}
	if cur, _ := fields["model"].(string); cur == upstreamModel {
		return raw
	}
	fields["model"] = upstreamModel
	out, err := json.Marshal(fields)
	if err != nil {
		return raw
	}
	return out
}

// injectSystemPrompt 把渠道配置的前置系统提示词注入请求体。
// 请求已有 system 消息时前置到第一条 system 消息的内容里（原文保留）；
// 没有 system 消息时在 messages 最前面插入一条。
// prompt 为空、或请求体不是合法的 chat 请求时原样返回，交给上游报错。
func injectSystemPrompt(raw []byte, prompt string) []byte {
	if prompt == "" {
		return raw
	}
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		return raw
	}
	msgs, ok := fields["messages"].([]any)
	if !ok || len(msgs) == 0 {
		return raw
	}
	for _, m := range msgs {
		obj, ok := m.(map[string]any)
		if !ok {
			continue
		}
		if role, _ := obj["role"].(string); role != "system" {
			continue
		}
		obj["content"] = prependContent(obj["content"], prompt)
		out, err := json.Marshal(fields)
		if err != nil {
			return raw
		}
		return out
	}
	sys := map[string]any{"role": "system", "content": prompt}
	fields["messages"] = append([]any{sys}, msgs...)
	out, err := json.Marshal(fields)
	if err != nil {
		return raw
	}
	return out
}

// prependContent 把 prompt 放到原内容前面，兼容字符串与多模态 content 数组。
func prependContent(content any, prompt string) any {
	switch v := content.(type) {
	case string:
		if v == "" {
			return prompt
		}
		return prompt + "\n" + v
	case []any:
		part := map[string]any{"type": "text", "text": prompt}
		return append([]any{part}, v...)
	default:
		return prompt
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func join(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += "; "
		}
		out += s
	}
	return out
}
