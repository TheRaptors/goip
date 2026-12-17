// Package source 实现各在线 IP 归属数据源的查询，并把结果统一为 Record。
package source

import "context"

// Options 控制各数据源的请求参数。
type Options struct {
	Lang        string // ip-api.com / ipwho.is 的返回语言，如 zh-CN、en
	IPInfoToken string // ipinfo.io API token（可选）
}

// Source 是一个在线 IP 归属信息数据源。
type Source interface {
	Name() string        // 唯一标识，用于 -s 选择与输出展示
	Site() string        // 所属网站
	Description() string // 简介
	Default() bool       // 是否属于默认数据源集合
	Query(ctx context.Context, ip string, opt Options) (*Record, error)
}

// All 返回所有内置数据源，顺序即输出顺序（默认数据源在前）。
func All() []Source {
	return []Source{
		&ipSBSource{},
		&ipinfoSource{},
		&zxincSource{},
		&ipAPISource{},
		&ipwhoisSource{},
		&cipccSource{},
		&dbIPSource{},
		&rdapSource{},
	}
}

var aliases = map[string]string{
	"ipsb":    "ip.sb",
	"ipinfo":  "ipinfo.io",
	"cip":     "cip.cc",
	"ipapi":   "ip-api.com",
	"ipwhois": "ipwho.is",
	"dbip":    "db-ip",
	"whois":   "rdap",
}

// Alias 将数据源别名解析为规范名称。
func Alias(name string) (string, bool) {
	canonical, ok := aliases[name]
	return canonical, ok
}
