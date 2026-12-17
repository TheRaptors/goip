package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/fatih/color"

	"goip/internal/source"
)

type queryJSON struct {
	Query   string          `json:"query,omitempty"`
	IP      string          `json:"ip"`
	Results []source.Result `json:"results"`
}

type myIPJSON struct {
	IP         string                   `json:"ip"`
	Reflectors []source.ReflectorResult `json:"reflectors"`
	Results    []source.Result          `json:"results"`
}

var (
	styleIP     = color.New(color.Bold)
	styleSource = color.New(color.FgCyan)
	styleErr    = color.New(color.FgRed)
)

// renderIPText 以表格形式输出一个 IP 的各数据源结果。
func renderIPText(w io.Writer, header string, results []source.Result) {
	fmt.Fprintln(w, styleIP.Sprint(header))
	newResultTable(results).render(w)
}

func newResultTable(results []source.Result) *table {
	t := &table{
		headers:   []string{"数据源", "归属地", "运营商 / 组织", "备注"},
		maxWidths: []int{0, 38, 40, 30},
	}
	for _, r := range results {
		if r.OK && r.Data != nil {
			t.rows = append(t.rows, []tableCell{
				{text: r.Source, style: styleSource},
				{text: locationCell(r.Data)},
				{text: networkCell(r.Data)},
				{text: notesCell(r.Data)},
			})
			continue
		}
		msg := r.Error
		if msg == "" {
			msg = "无数据"
		}
		t.rows = append(t.rows, []tableCell{
			{text: r.Source, style: styleSource},
			{text: "✗ " + msg, span: 3, style: styleErr},
		})
	}
	return t
}

func locationCell(r *source.Record) string {
	if r == nil {
		return "-"
	}
	if r.Location != "" {
		return r.Location
	}
	country := r.Country
	if country == "" {
		country = r.CountryCode
	}
	if loc := joinNonEmpty(" ", country, r.Region, r.City); loc != "" {
		return loc
	}
	return "-"
}

func networkCell(r *source.Record) string {
	if r == nil {
		return "-"
	}
	var nets []string
	add := func(v string) {
		v = strings.TrimSpace(v)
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
	add(joinNonEmpty(" ", r.ASN, r.ASName))
	add(r.ISP)
	org := r.Org
	if r.ASN != "" {
		org = strings.TrimSpace(strings.TrimPrefix(org, r.ASN))
	}
	add(org)
	if len(nets) == 0 {
		return "-"
	}
	return strings.Join(nets, " / ")
}

func notesCell(r *source.Record) string {
	if r == nil {
		return "-"
	}
	var parts []string
	if r.Hostname != "" {
		parts = append(parts, "主机名: "+r.Hostname)
	}
	if r.Extra != nil {
		extra := func(key, label string) {
			if v, ok := r.Extra[key].(string); ok && v != "" {
				if label != "" {
					parts = append(parts, label+": "+v)
				} else {
					parts = append(parts, v)
				}
			}
		}
		extra("network", "网络")
		extra("range", "号段")
		extra("type", "")
		extra("registered", "注册")
		extra("abuse", "滥用")
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " · ")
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

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
