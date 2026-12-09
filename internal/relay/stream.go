package relay

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
)

// 透传上游 SSE 到客户端。写出响应头后无法降级：
// 客户端断开/上游断流只影响日志，不再尝试下一候选。
func StreamProxy(ctx context.Context, w http.ResponseWriter, src io.ReadCloser) error {
	defer src.Close()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		return errStreamingUnsupported
	}
	reader := bufio.NewReaderSize(src, 64<<10)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			if _, werr := w.Write(line); werr != nil {
				return werr // client disconnected
			}
			flusher.Flush()
		}
		if err == nil {
			continue
		}
		if err == io.EOF {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err() // client aborted mid-stream
		}
		return err // upstream interrupted
	}
}

var errStreamingUnsupported = io.ErrClosedPipe

// isSSEDoneLine 判断一行是否为 SSE 流结束标记 `data: [DONE]`。
func isSSEDoneLine(line []byte) bool {
	s := bytes.TrimSpace(line)
	if !bytes.HasPrefix(s, []byte("data:")) {
		return false
	}
	return bytes.Equal(bytes.TrimSpace(s[len("data:"):]), []byte("[DONE]"))
}
