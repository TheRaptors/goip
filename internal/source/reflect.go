package source

import (
	"context"
	"net/netip"
	"strings"
	"sync"
	"time"
)

type reflector struct {
	name string
	url  string
}

// reflectors 用于探测本机公网 IP 的“回显”服务。
var reflectors = []reflector{
	{"ifconfig.me", "https://ifconfig.me/ip"},
	{"ip.sb", "https://api.ip.sb/ip"},
	{"ipinfo.io", "https://ipinfo.io/ip"},
}

// ReflectorResult 是单个回显服务探测本机 IP 的结果。
type ReflectorResult struct {
	Name      string `json:"name"`
	OK        bool   `json:"ok"`
	IP        string `json:"ip,omitempty"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

// ReflectorNames 返回所有回显服务的名称列表。
func ReflectorNames() string {
	names := make([]string, 0, len(reflectors))
	for _, r := range reflectors {
		names = append(names, r.name)
	}
	return strings.Join(names, ", ")
}

// DetectMyIP 并发请求所有回显服务，返回各服务看到的本机公网 IP。
func DetectMyIP(ctx context.Context, timeout time.Duration) []ReflectorResult {
	results := make([]ReflectorResult, len(reflectors))
	var wg sync.WaitGroup
	for i, r := range reflectors {
		wg.Add(1)
		go func(i int, r reflector) {
			defer wg.Done()
			start := time.Now()
			qctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			body, err := fetch(qctx, r.url, "", nil)
			lat := time.Since(start).Milliseconds()
			if err != nil {
				results[i] = ReflectorResult{Name: r.name, LatencyMs: lat, Error: FriendlyError(err)}
				return
			}
			addr, err := netip.ParseAddr(strings.TrimSpace(string(body)))
			if err != nil {
				results[i] = ReflectorResult{Name: r.name, LatencyMs: lat, Error: "响应不是有效 IP: " + bodySnippet(body)}
				return
			}
			results[i] = ReflectorResult{Name: r.name, OK: true, IP: addr.String(), LatencyMs: lat}
		}(i, r)
	}
	wg.Wait()
	return results
}
