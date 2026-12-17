package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	Version   = "1.0.0"
	userAgent = "goip/" + Version
	curlUA    = "curl/8.5.0"
)

var httpClient = &http.Client{
	Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConns:        32,
		IdleConnTimeout:     30 * time.Second,
		TLSHandshakeTimeout: 5 * time.Second,
	},
}

// httpError 表示数据源返回了非 200 的 HTTP 状态。
type httpError struct {
	StatusCode int
	Status     string
	Body       string
	summary    string
}

func (e *httpError) Error() string {
	if e.summary != "" {
		return e.summary
	}
	if e.Body == "" {
		return "HTTP " + e.Status
	}
	return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Body)
}

func newHTTPError(statusCode int, status string, body []byte) *httpError {
	return &httpError{
		StatusCode: statusCode,
		Status:     status,
		Body:       bodySnippet(body),
		summary:    httpErrorSummary(statusCode, status, body),
	}
}

// httpErrorSummary 把非 200 响应转换成简短可读的提示，不把错误页正文
// （例如 Cloudflare 的拦截响应）直接展示给用户。
func httpErrorSummary(statusCode int, status string, body []byte) string {
	switch {
	case statusCode == 403:
		return "HTTP 403"
	case statusCode == 429:
		return "HTTP 429 请求被限流（可稍后重试）"
	case statusCode == 408:
		return "HTTP 408 请求超时"
	case statusCode == 404:
		return "HTTP 404 未找到"
	case statusCode >= 500:
		return fmt.Sprintf("HTTP %d 服务端错误（可稍后重试）", statusCode)
	}
	var apiErr struct {
		Title   string `json:"title"`
		Detail  string `json:"detail"`
		Message string `json:"message"`
	}
	if len(body) > 0 && json.Unmarshal(body, &apiErr) == nil {
		if title := cleanInline(apiErr.Title); title != "" {
			return fmt.Sprintf("HTTP %d: %s", statusCode, truncateRunes(title, 60))
		}
		if msg := cleanInline(apiErr.Message); msg != "" {
			return fmt.Sprintf("HTTP %d: %s", statusCode, truncateRunes(msg, 60))
		}
		if detail := cleanInline(apiErr.Detail); detail != "" {
			return fmt.Sprintf("HTTP %d: %s", statusCode, truncateRunes(detail, 60))
		}
	}
	if s := cleanInline(string(body)); s != "" && !strings.HasPrefix(s, "<") && !strings.HasPrefix(s, "{") {
		return fmt.Sprintf("HTTP %d: %s", statusCode, truncateRunes(s, 60))
	}
	return "HTTP " + status
}

func fetch(ctx context.Context, rawURL, ua string, headers map[string]string) ([]byte, error) {
	if ua == "" {
		ua = userAgent
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", ua)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			return nil, ue.Err
		}
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, newHTTPError(resp.StatusCode, resp.Status, body)
	}
	return body, nil
}

func fetchJSON(ctx context.Context, rawURL, ua string, out any) error {
	body, err := fetch(ctx, rawURL, ua, map[string]string{"Accept": "application/json"})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("解析响应失败: %v（响应: %s）", err, bodySnippet(body))
	}
	return nil
}

// bodySnippet 压缩空白并截断响应体，便于把错误信息放在一行里展示。
func bodySnippet(b []byte) string {
	return truncateRunes(cleanInline(string(b)), 60)
}

func cleanInline(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "..."
}
