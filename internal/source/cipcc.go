package source

import (
	"context"
	"errors"
	"html"
	"regexp"
	"strings"
	"unicode/utf8"
)

type cipccSource struct{}

func (*cipccSource) Name() string { return "cip.cc" }
func (*cipccSource) Site() string { return "https://www.cip.cc" }
func (*cipccSource) Description() string {
	return "中文归属地/运营商（含数据二/数据三，不支持 IPv6）；近期较易超时，默认不启用"
}
func (*cipccSource) Default() bool { return false }

func (*cipccSource) Query(ctx context.Context, ip string, opt Options) (*Record, error) {
	// cip.cc 通过 User-Agent 区分命令行与浏览器访问，非 curl UA 会返回 HTML 页面。
	body, err := fetch(ctx, "https://www.cip.cc/"+ip, curlUA, nil)
	if err != nil {
		var he *httpError
		if errors.As(err, &he) && he.StatusCode == 404 {
			return nil, errors.New("未查询到结果（HTTP 404），cip.cc 可能不支持 IPv6 或该地址")
		}
		return nil, err
	}
	text := string(body)
	if strings.Contains(strings.ToLower(text), "<pre") {
		text = extractPre(text)
	}
	fields := parseCipcc(text)
	loc := fields["地址"]
	if loc == "" {
		if msg := fields["msg"]; msg != "" {
			return nil, errors.New(msg)
		}
		return nil, errors.New("未查询到归属信息")
	}
	r := &Record{
		IP:       ip,
		Location: loc,
		ISP:      fields["运营商"],
	}
	extra := map[string]any{}
	for _, k := range []string{"数据二", "数据三"} {
		if v := fields[k]; v != "" {
			extra[k] = v
		}
	}
	if len(extra) > 0 {
		r.Extra = extra
	}
	return r, nil
}

var (
	preRe = regexp.MustCompile(`(?is)<pre[^>]*>(.*?)</pre>`)
	tagRe = regexp.MustCompile(`(?s)<[^>]*>`)
)

func extractPre(page string) string {
	m := preRe.FindStringSubmatch(page)
	if m == nil {
		return page
	}
	return html.UnescapeString(tagRe.ReplaceAllString(m[1], ""))
}

// parseCipcc 解析 cip.cc 的 "键 : 值" 文本响应。
func parseCipcc(text string) map[string]string {
	fields := make(map[string]string)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		idx := strings.IndexAny(line, ":：")
		if idx < 0 {
			continue
		}
		// 冒号可能是全角字符（多字节），按 rune 长度跳过
		_, colonSize := utf8.DecodeRuneInString(line[idx:])
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+colonSize:])
		if key == "" || val == "" {
			continue
		}
		if _, exists := fields[key]; !exists {
			fields[key] = val
		}
	}
	return fields
}
