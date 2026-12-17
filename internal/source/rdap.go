package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type rdapSource struct{}

func (*rdapSource) Name() string { return "rdap" }
func (*rdapSource) Site() string { return "https://rdap.org" }
func (*rdapSource) Description() string {
	return "权威 WHOIS(RDAP) 注册归属：网络名/号段/注册人/滥用联系/注册时间（部分网络环境可能不可达）"
}
func (*rdapSource) Default() bool { return false }

type rdapResp struct {
	Handle       string       `json:"handle"`
	Name         string       `json:"name"`
	Type         string       `json:"type"`
	Country      string       `json:"country"`
	StartAddress string       `json:"startAddress"`
	EndAddress   string       `json:"endAddress"`
	Entities     []rdapEntity `json:"entities"`
	Events       []struct {
		Action string `json:"eventAction"`
		Date   string `json:"eventDate"`
	} `json:"events"`
	ErrorCode int `json:"errorCode"`
}

type rdapEntity struct {
	Roles      []string `json:"roles"`
	Handle     string   `json:"handle"`
	VCardArray []any    `json:"vcardArray"`
}

func (e *rdapEntity) hasRole(role string) bool {
	for _, r := range e.Roles {
		if strings.EqualFold(r, role) {
			return true
		}
	}
	return false
}

// vcardProps 提取 vCard 的属性列表，每个属性形如 [名称, 参数, 类型, 值]。
func (e *rdapEntity) vcardProps() [][]any {
	if len(e.VCardArray) < 2 {
		return nil
	}
	raw, ok := e.VCardArray[1].([]any)
	if !ok {
		return nil
	}
	props := make([][]any, 0, len(raw))
	for _, p := range raw {
		if arr, ok := p.([]any); ok {
			props = append(props, arr)
		}
	}
	return props
}

func (e *rdapEntity) vcardValue(name string) string {
	for _, p := range e.vcardProps() {
		if len(p) < 4 {
			continue
		}
		if n, _ := p[0].(string); !strings.EqualFold(n, name) {
			continue
		}
		if s, ok := p[3].(string); ok {
			if s = strings.TrimSpace(s); s != "" {
				return s
			}
		}
	}
	return ""
}

func (*rdapSource) Query(ctx context.Context, ip string, opt Options) (*Record, error) {
	// rdap.org 是 RDAP 引导服务，会 302 到对应 RIR 的权威接口（APNIC/ARIN/RIPE 等）。
	var resp rdapResp
	accept := map[string]string{"Accept": "application/rdap+json, application/json"}
	body, err := fetch(ctx, "https://rdap.org/ip/"+ip, "", accept)
	if err != nil {
		var he *httpError
		if errors.As(err, &he) && he.StatusCode == 404 {
			return nil, errors.New("未找到 RDAP 注册记录（HTTP 404）")
		}
		return nil, err
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("解析响应失败: %v（响应: %s）", err, bodySnippet(body))
	}
	if resp.ErrorCode != 0 {
		return nil, fmt.Errorf("RDAP 查询失败（errorCode %d）", resp.ErrorCode)
	}

	r := &Record{
		IP:          ip,
		Country:     resp.Country,
		CountryCode: resp.Country,
	}

	var registrant string
	for i := range resp.Entities {
		e := &resp.Entities[i]
		if e.hasRole("registrant") {
			registrant = e.vcardValue("fn")
			break
		}
	}
	if registrant == "" {
		for i := range resp.Entities {
			if fn := resp.Entities[i].vcardValue("fn"); fn != "" {
				registrant = fn
				break
			}
		}
	}
	r.Org = registrant

	var abuse string
	for i := range resp.Entities {
		if resp.Entities[i].hasRole("abuse") {
			abuse = resp.Entities[i].vcardValue("email")
			if abuse == "" {
				abuse = resp.Entities[i].vcardValue("fn")
			}
			if abuse != "" {
				break
			}
		}
	}

	var registered string
	for _, ev := range resp.Events {
		if strings.EqualFold(ev.Action, "registration") && len(ev.Date) >= 10 {
			registered = ev.Date[:10]
			break
		}
	}

	ipRange := ""
	if resp.StartAddress != "" {
		ipRange = resp.StartAddress
		if resp.EndAddress != "" {
			ipRange += " - " + resp.EndAddress
		}
	}

	extra := map[string]any{}
	addExtra := func(k, v string) {
		if v != "" {
			extra[k] = v
		}
	}
	addExtra("network", resp.Name)
	addExtra("handle", resp.Handle)
	addExtra("range", ipRange)
	addExtra("type", resp.Type)
	addExtra("registrant", registrant)
	addExtra("abuse", abuse)
	addExtra("registered", registered)
	if len(extra) > 0 {
		r.Extra = extra
	}

	var parts []string
	for _, v := range []string{resp.Name, ipRange, resp.Country, resp.Type} {
		if v != "" {
			parts = append(parts, v)
		}
	}
	if registrant != "" {
		parts = append(parts, "注册人: "+registrant)
	}
	if abuse != "" {
		parts = append(parts, "滥用联系: "+abuse)
	}
	if registered != "" {
		parts = append(parts, "注册: "+registered)
	}
	if len(parts) == 0 {
		return nil, errors.New("RDAP 响应中无归属信息")
	}
	r.summary = strings.Join(parts, " | ")
	return r, nil
}
