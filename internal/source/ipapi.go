package source

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

type ipAPISource struct{}

func (*ipAPISource) Name() string { return "ip-api.com" }
func (*ipAPISource) Site() string { return "https://ip-api.com" }
func (*ipAPISource) Description() string {
	return "中文，含 ISP/组织/ASN（免费版仅支持 HTTP，限 45 次/分钟）"
}
func (*ipAPISource) Default() bool { return true }

type ipAPISourceResp struct {
	Status      string  `json:"status"`
	Message     string  `json:"message"`
	Country     string  `json:"country"`
	CountryCode string  `json:"countryCode"`
	RegionName  string  `json:"regionName"`
	City        string  `json:"city"`
	Zip         string  `json:"zip"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
	Timezone    string  `json:"timezone"`
	ISP         string  `json:"isp"`
	Org         string  `json:"org"`
	AS          string  `json:"as"`
	Query       string  `json:"query"`
}

func (*ipAPISource) Query(ctx context.Context, ip string, opt Options) (*Record, error) {
	lang := opt.Lang
	if lang == "" {
		lang = "zh-CN"
	}
	rawURL := fmt.Sprintf(
		"http://ip-api.com/json/%s?lang=%s&fields=status,message,country,countryCode,regionName,city,zip,lat,lon,timezone,isp,org,as,query",
		ip, url.QueryEscape(lang),
	)
	var resp ipAPISourceResp
	if err := fetchJSON(ctx, rawURL, "", &resp); err != nil {
		return nil, err
	}
	if resp.Status != "success" {
		return nil, errors.New(translateIPAPIMessage(resp.Message))
	}
	r := &Record{
		IP:          resp.Query,
		Country:     resp.Country,
		CountryCode: resp.CountryCode,
		Region:      resp.RegionName,
		City:        resp.City,
		ISP:         resp.ISP,
		Org:         resp.Org,
		Timezone:    resp.Timezone,
		Postal:      resp.Zip,
		Latitude:    floatPtr(resp.Lat),
		Longitude:   floatPtr(resp.Lon),
	}
	if r.IP == "" {
		r.IP = ip
	}
	r.ASN, r.ASName = splitASN(resp.AS)
	return r, nil
}

func translateIPAPIMessage(msg string) string {
	switch strings.ToLower(strings.TrimSpace(msg)) {
	case "private range":
		return "私有地址（private range）"
	case "reserved range":
		return "保留地址（reserved range）"
	case "invalid query":
		return "无效的查询（invalid query）"
	case "quota exceeded":
		return "请求超限（quota exceeded）"
	}
	if strings.TrimSpace(msg) == "" {
		return "查询失败（status != success）"
	}
	return msg
}
