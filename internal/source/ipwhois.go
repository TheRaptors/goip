package source

import (
	"context"
	"errors"
	"fmt"
	"net/url"
)

type ipwhoisSource struct{}

func (*ipwhoisSource) Name() string { return "ipwho.is" }
func (*ipwhoisSource) Site() string { return "https://ipwho.is" }
func (*ipwhoisSource) Description() string {
	return "中文，含 ASN、组织、时区"
}
func (*ipwhoisSource) Default() bool { return true }

type ipwhoisResp struct {
	IP          string  `json:"ip"`
	Success     bool    `json:"success"`
	Message     string  `json:"message"`
	Country     string  `json:"country"`
	CountryCode string  `json:"country_code"`
	Region      string  `json:"region"`
	City        string  `json:"city"`
	Postal      string  `json:"postal"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Connection  struct {
		ASN    int    `json:"asn"`
		Org    string `json:"org"`
		ISP    string `json:"isp"`
		Domain string `json:"domain"`
	} `json:"connection"`
	Timezone struct {
		ID string `json:"id"`
	} `json:"timezone"`
}

func (*ipwhoisSource) Query(ctx context.Context, ip string, opt Options) (*Record, error) {
	lang := opt.Lang
	if lang == "" {
		lang = "zh-CN"
	}
	rawURL := "https://ipwho.is/" + ip + "?lang=" + url.QueryEscape(lang)
	var resp ipwhoisResp
	if err := fetchJSON(ctx, rawURL, "", &resp); err != nil {
		return nil, err
	}
	if !resp.Success {
		msg := resp.Message
		if msg == "" {
			msg = "查询失败"
		}
		return nil, errors.New(msg)
	}
	r := &Record{
		IP:          resp.IP,
		Country:     resp.Country,
		CountryCode: resp.CountryCode,
		Region:      resp.Region,
		City:        resp.City,
		Postal:      resp.Postal,
		ISP:         resp.Connection.ISP,
		Org:         resp.Connection.Org,
		ASName:      resp.Connection.Org,
		Timezone:    resp.Timezone.ID,
		Latitude:    floatPtr(resp.Latitude),
		Longitude:   floatPtr(resp.Longitude),
	}
	if r.IP == "" {
		r.IP = ip
	}
	if resp.Connection.ASN > 0 {
		r.ASN = fmt.Sprintf("AS%d", resp.Connection.ASN)
	}
	return r, nil
}
