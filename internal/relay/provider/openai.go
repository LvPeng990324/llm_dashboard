package provider

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// Endpoint 是上游连接描述。
type Endpoint struct {
	BaseURL string
	APIKey  string
}

// UpstreamRequest 是一次上游调用的输入。
type UpstreamRequest struct {
	Method string
	Path   string // 如 /chat/completions、/messages
	Body   []byte
	Stream bool
}

// Result 只承载 HTTP 层结果；传输层失败通过 error 返回。
type Result struct {
	HTTPStatus int
	Header     http.Header
	Body       []byte
	Stream     io.ReadCloser
}

const (
	maxUpstreamBodyBytes  = 32 << 20
	maxUpstreamErrorBytes = 1 << 20
)

func is2xx(status int) bool { return status >= 200 && status < 300 }

// OK 报告上游是否返回 2xx。
func (r Result) OK() bool { return is2xx(r.HTTPStatus) }

// ErrStreamFirstByteTimeout 流式等待上游响应头超时。
var ErrStreamFirstByteTimeout = errors.New("stream first byte timeout")

type OpenAI struct {
	client                 *http.Client
	requestTimeout         time.Duration
	streamFirstByteTimeout time.Duration
}

func NewOpenAI(client *http.Client, requestTimeout, streamFirstByteTimeout time.Duration) *OpenAI {
	return &OpenAI{client: client, requestTimeout: requestTimeout, streamFirstByteTimeout: streamFirstByteTimeout}
}

// Do 转发一次请求：非流式整体超时并读完 body；流式只等响应头，body 留给调用方逐行透传。
func (p *OpenAI) Do(ctx context.Context, ep Endpoint, req UpstreamRequest) (Result, error) {
	target := strings.TrimSuffix(ep.BaseURL, "/") + req.Path
	r, err := http.NewRequestWithContext(ctx, req.Method, target, bytes.NewReader(req.Body))
	if err != nil {
		return Result{}, err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+ep.APIKey)
	if req.Stream {
		r.Header.Set("Accept", "text/event-stream")
		return p.doStream(ctx, r)
	}
	return p.doNonStream(ctx, r)
}

// doNonStream 整体超时；body 在超时内读完，随后取消 ctx 无副作用。
func (p *OpenAI) doNonStream(ctx context.Context, r *http.Request) (Result, error) {
	tctx, cancel := context.WithTimeout(ctx, p.requestTimeout)
	defer cancel()
	resp, err := p.client.Do(r.WithContext(tctx))
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamBodyBytes))
	if err != nil {
		return Result{HTTPStatus: resp.StatusCode}, err
	}
	return Result{HTTPStatus: resp.StatusCode, Header: resp.Header, Body: body}, nil
}

type chatOutcome struct {
	resp *http.Response
	err  error
}

// doStream 竞速实现首字节（响应头）超时；超时后取消 in-flight 请求并回收迟到响应。
func (p *OpenAI) doStream(ctx context.Context, r *http.Request) (Result, error) {
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan chatOutcome, 1)
	go func() {
		resp, err := p.client.Do(r.WithContext(rctx))
		done <- chatOutcome{resp, err}
	}()
	timer := time.NewTimer(p.streamFirstByteTimeout)
	defer timer.Stop()
	select {
	case o := <-done:
		if o.err != nil {
			cancel()
			return Result{}, o.err
		}
		if !is2xx(o.resp.StatusCode) {
			defer o.resp.Body.Close()
			defer cancel()
			body, _ := io.ReadAll(io.LimitReader(o.resp.Body, maxUpstreamErrorBytes))
			return Result{HTTPStatus: o.resp.StatusCode, Header: o.resp.Header, Body: body}, nil
		}
		return Result{HTTPStatus: o.resp.StatusCode, Header: o.resp.Header,
			Stream: cancelReadCloser{ReadCloser: o.resp.Body, cancel: cancel}}, nil
	case <-timer.C:
		cancel()
		discardLateResponse(done)
		return Result{}, ErrStreamFirstByteTimeout
	case <-ctx.Done():
		cancel()
		discardLateResponse(done)
		return Result{}, ctx.Err()
	}
}

// discardLateResponse 在超时/取消后回收可能迟到的响应，避免连接泄漏。
func discardLateResponse(done <-chan chatOutcome) {
	go func() {
		if o := <-done; o.resp != nil {
			o.resp.Body.Close()
		}
	}()
}

// cancelReadCloser 关闭时同时取消请求 ctx，释放底层连接资源。
type cancelReadCloser struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c cancelReadCloser) Close() error {
	err := c.ReadCloser.Close()
	c.cancel()
	return err
}
