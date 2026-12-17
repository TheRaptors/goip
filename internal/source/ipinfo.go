package source

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type ipinfoSource struct{}

func (*ipinfoSource) Name() string { return "ipinfo.io" }
func (*ipinfoSource) Site() string { return "https://ipinfo.io" }
func (*ipinfoSource) Description() string {
	return "JSON，含主机名、ASN/组织；可选 token（--ipinfo-token 或环境变量 IPINFO_TOKEN）"
}
func (*ipinfoSource) Default() bool { return true }

type ipinfoResp struct {
	IP       string `json:"ip"`
	Hostname string `json:"hostname"`
	City     string `json:"city"`
	Region   string `json:"region"`
	Country  string `json:"country"`
	Loc      string `json:"loc"`
	Org      string `json:"org"`
	Postal   string `json:"postal"`
	Timezone string `json:"timezone"`
	Bogon    bool   `json:"bogon"`
	Error    *struct {
		Title   string `json:"title"`
		Message string `json:"message"`
	} `json:"error"`
}

func (*ipinfoSource) Query(ctx context.Context, ip string, opt Options) (*Record, error) {
	rawURL := "https://ipinfo.io/" + ip + "/json"
	if opt.IPInfoToken != "" {
		rawURL += "?token=" + url.QueryEscape(opt.IPInfoToken)
	}
	var resp ipinfoResp
	if err := fetchJSON(ctx, rawURL, "", &resp); err != nil {
		var he *httpError
		if errors.As(err, &he) && (he.StatusCode == 406 || he.StatusCode == 429) {
			return nil, fmt.Errorf("请求被限流（HTTP %d），请稍后重试或使用 --ipinfo-token", he.StatusCode)
		}
		return nil, err
	}
	if resp.Error != nil {
		msg := resp.Error.Message
		if msg == "" {
			msg = resp.Error.Title
		}
		return nil, errors.New(msg)
	}
	if resp.Bogon {
		return nil, errors.New("bogon（保留/内网地址，无归属信息）")
	}
	r := &Record{
		IP:          resp.IP,
		CountryCode: resp.Country,
		Region:      resp.Region,
		City:        resp.City,
		Hostname:    resp.Hostname,
		Postal:      resp.Postal,
		Timezone:    resp.Timezone,
	}
	if resp.IP == "" {
		r.IP = ip
	}
	if resp.Org != "" {
		r.Org = resp.Org
		r.ASN, r.ASName = splitASN(resp.Org)
	}
	if lat, lon, ok := parseLoc(resp.Loc); ok {
		r.Latitude = floatPtr(lat)
		r.Longitude = floatPtr(lon)
	}
	return r, nil
}

// parseLoc 解析 ipinfo.io 的 "lat,lon" 字段。
func parseLoc(loc string) (lat, lon float64, ok bool) {
	parts := strings.Split(loc, ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	lat, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	lon, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return lat, lon, true
}
