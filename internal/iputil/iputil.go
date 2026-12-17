// Package iputil 提供 IP 地址的解析、从文本中提取以及域名解析等工具函数。
package iputil

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	ipv4Re    = regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}`)
	ipv6TokRe = regexp.MustCompile(`[0-9A-Fa-f:]+`)
	domainRe  = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$`)
)

// ParseIP 解析单个 IP 字符串（容忍 [] 包裹与 IPv6 zone），返回规范形式。
func ParseIP(s string) (string, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return "", false
	}
	if addr.Zone() != "" {
		addr = addr.WithZone("")
	}
	return addr.String(), true
}

// ExtractIPs 从任意文本中按出现顺序提取 IPv4/IPv6 地址并去重。
func ExtractIPs(text string) []string {
	type located struct {
		pos int
		ip  string
	}
	var found []located

	// IPv4
	for _, loc := range ipv4Re.FindAllStringIndex(text, -1) {
		if loc[0] > 0 && isDigitOrDot(text[loc[0]-1]) {
			continue
		}
		if loc[1] < len(text) && isDigitOrDot(text[loc[1]]) {
			continue
		}
		addr, err := netip.ParseAddr(text[loc[0]:loc[1]])
		if err != nil || !addr.Is4() {
			continue
		}
		found = append(found, located{loc[0], addr.String()})
	}

	// IPv6：按“十六进制字符+冒号”切分候选，再交给 netip 严格校验
	for _, loc := range ipv6TokRe.FindAllStringIndex(text, -1) {
		tok := text[loc[0]:loc[1]]
		if strings.Count(tok, ":") < 2 {
			continue
		}
		cand := strings.TrimLeft(tok, ":")
		if cand == "" {
			continue
		}
		// 保留原样的前导 "::"（如 ::1、::ffff:...）
		if strings.HasPrefix(tok, "::") {
			cand = "::" + cand
		}
		cand = strings.TrimRight(cand, ":")
		if strings.HasSuffix(tok, "::") {
			cand += "::"
		}
		addr, err := netip.ParseAddr(cand)
		if err != nil || !addr.Is6() || addr.IsUnspecified() {
			continue
		}
		found = append(found, located{loc[0], addr.String()})
	}

	sort.SliceStable(found, func(i, j int) bool { return found[i].pos < found[j].pos })
	seen := make(map[string]bool, len(found))
	out := make([]string, 0, len(found))
	for _, f := range found {
		if seen[f.ip] {
			continue
		}
		seen[f.ip] = true
		out = append(out, f.ip)
	}
	return out
}

func isDigitOrDot(b byte) bool {
	return (b >= '0' && b <= '9') || b == '.'
}

// LooksLikeDomain 判断字符串是否像一个可解析的域名。
func LooksLikeDomain(s string) bool {
	s = strings.TrimSuffix(strings.TrimSpace(s), ".")
	if s == "" || len(s) > 253 || !domainRe.MatchString(s) {
		return false
	}
	tld := s[strings.LastIndex(s, ".")+1:]
	for i := 0; i < len(tld); i++ {
		if tld[i] < '0' || tld[i] > '9' {
			return true
		}
	}
	return false
}

// ResolveDomain 解析域名得到去重后的 IP 列表，IPv4 排在 IPv6 之前。
func ResolveDomain(ctx context.Context, domain string) ([]string, error) {
	rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupHost(rctx, domain)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var v4, v6 []string
	for _, a := range addrs {
		ip, ok := ParseIP(a)
		if !ok || seen[ip] {
			continue
		}
		seen[ip] = true
		if addr, err := netip.ParseAddr(ip); err == nil && addr.Is4() {
			v4 = append(v4, ip)
		} else {
			v6 = append(v6, ip)
		}
	}
	out := append(v4, v6...)
	if len(out) == 0 {
		return nil, errors.New("没有解析到地址")
	}
	return out, nil
}
