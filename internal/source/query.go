package source

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// Result 是单个数据源对某个 IP 的查询结果。
type Result struct {
	Source    string  `json:"source"`
	OK        bool    `json:"ok"`
	LatencyMs int64   `json:"latency_ms"`
	Data      *Record `json:"data,omitempty"`
	Error     string  `json:"error,omitempty"`
}

// maxAttempts 是单个数据源的最大尝试次数（含首次请求）。
const maxAttempts = 2

// QueryAll 并发查询所有数据源，结果顺序与 sources 一致。
func QueryAll(ctx context.Context, ip string, sources []Source, opt Options, timeout time.Duration) []Result {
	results := make([]Result, len(sources))
	var wg sync.WaitGroup
	for i, s := range sources {
		wg.Add(1)
		go func(i int, s Source) {
			defer wg.Done()
			start := time.Now()
			rec, err := queryWithRetry(ctx, s, ip, opt, timeout)
			res := Result{Source: s.Name(), LatencyMs: time.Since(start).Milliseconds()}
			if err != nil {
				res.Error = FriendlyError(err)
			} else {
				res.OK = true
				res.Data = rec
			}
			results[i] = res
		}(i, s)
	}
	wg.Wait()
	return results
}

// queryWithRetry 在总超时预算内对偶发失败（超时、网络抖动、403/429/5xx）重试一次。
func queryWithRetry(ctx context.Context, s Source, ip string, opt Options, timeout time.Duration) (*Record, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		attemptTimeout := remaining
		if attempt < maxAttempts {
			// 首次尝试只使用约 2/3 预算，给重试留出时间
			attemptTimeout = remaining * 2 / 3
		}
		qctx, cancel := context.WithTimeout(ctx, attemptTimeout)
		rec, err := s.Query(qctx, ip, opt)
		cancel()
		if err == nil {
			return rec, nil
		}
		lastErr = err
		if attempt == maxAttempts || !retryable(err) {
			break
		}
		wait := 150 * time.Millisecond
		if rem := time.Until(deadline); wait >= rem {
			wait = 0
		}
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			}
		}
	}
	if lastErr == nil {
		lastErr = context.DeadlineExceeded
	}
	return nil, lastErr
}

// retryable 判断错误是否属于值得重试一次的偶发失败。
func retryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	var he *httpError
	if errors.As(err, &he) {
		return he.StatusCode == 403 || he.StatusCode == 408 || he.StatusCode == 429 || he.StatusCode >= 500
	}
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// FriendlyError 把底层错误转换为适合终端展示的简短文本。
func FriendlyError(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "请求超时"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "请求超时"
	}
	if errors.Is(err, context.Canceled) {
		return "已取消"
	}
	return truncateRunes(cleanInline(err.Error()), 100)
}
