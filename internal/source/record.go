package source

import (
	"regexp"
	"strings"
)

// Record 是各数据源统一后的查询结果。
type Record struct {
	IP          string         `json:"ip"`
	Country     string         `json:"country,omitempty"`
	CountryCode string         `json:"country_code,omitempty"`
	Region      string         `json:"region,omitempty"`
	City        string         `json:"city,omitempty"`
	Location    string         `json:"location,omitempty"`
	ISP         string         `json:"isp,omitempty"`
	Org         string         `json:"org,omitempty"`
	ASN         string         `json:"asn,omitempty"`
	ASName      string         `json:"as_name,omitempty"`
	Hostname    string         `json:"hostname,omitempty"`
	Timezone    string         `json:"timezone,omitempty"`
	Postal      string         `json:"postal,omitempty"`
	Latitude    *float64       `json:"latitude,omitempty"`
	Longitude   *float64       `json:"longitude,omitempty"`
	Extra       map[string]any `json:"extra,omitempty"`

	summary string // 数据源自定义的展示文本，为空时使用通用格式
}

// Display 返回该记录在终端中的单行摘要。
func (r *Record) Display() string {
	if r.summary != "" {
		return r.summary
	}
	var parts []string

	loc := r.Location
	if loc == "" {
		country := r.Country
		if country == "" {
			country = r.CountryCode
		}
		loc = joinNonEmpty(" ", country, r.Region, r.City)
	}
	if loc != "" {
		parts = append(parts, loc)
	}

	var nets []string
	addNet := func(v string) {
		if v == "" {
			return
		}
		for _, n := range nets {
			if containsFold(n, v) || containsFold(v, n) {
				return
			}
		}
		nets = append(nets, v)
	}
	addNet(joinNonEmpty(" ", r.ASN, r.ASName))
	addNet(r.ISP)
	addNet(r.Org)
	if len(nets) > 0 {
		parts = append(parts, strings.Join(nets, " / "))
	}

	if r.Hostname != "" {
		parts = append(parts, "主机名: "+r.Hostname)
	}
	if len(parts) == 0 {
		return "（无数据）"
	}
	return strings.Join(parts, " | ")
}

func containsFold(a, b string) bool {
	return strings.Contains(strings.ToLower(a), strings.ToLower(b))
}

func joinNonEmpty(sep string, items ...string) string {
	var out []string
	for _, s := range items {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, sep)
}

func floatPtr(f float64) *float64 { return &f }

var asnRe = regexp.MustCompile(`(?i)^AS(\d+)\s*(.*)$`)

// splitASN 拆分 "AS15169 Google LLC" 形式的字符串，无法匹配时原样放入 name。
func splitASN(s string) (asn, name string) {
	s = strings.TrimSpace(s)
	if m := asnRe.FindStringSubmatch(s); m != nil {
		return "AS" + m[1], strings.TrimSpace(m[2])
	}
	return "", s
}
