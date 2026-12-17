package source

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

type zxincSource struct{}

func (*zxincSource) Name() string { return "zxinc" }
func (*zxincSource) Site() string { return "https://ip.zxinc.org" }
func (*zxincSource) Description() string {
	return "中文归属地/运营商，支持 IPv6"
}
func (*zxincSource) Default() bool { return true }

type zxincResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Location string `json:"location"`
		Country  string `json:"country"`
		Local    string `json:"local"`
	} `json:"data"`
}

func (*zxincSource) Query(ctx context.Context, ip string, opt Options) (*Record, error) {
	rawURL := "https://ip.zxinc.org/api.php?type=json&ip=" + url.QueryEscape(ip)
	var resp zxincResp
	if err := fetchJSON(ctx, rawURL, "", &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		msg := cleanInline(resp.Msg)
		if msg == "" {
			msg = "查询失败"
		}
		return nil, errors.New(msg)
	}
	// 接口用 "–" 分隔国家/省/市，local 为运营商；部分值含制表符
	loc := cleanInline(strings.ReplaceAll(resp.Data.Country, "–", " "))
	if loc == "" {
		loc = cleanInline(strings.ReplaceAll(resp.Data.Location, "–", " "))
	}
	isp := cleanInline(resp.Data.Local)
	if loc == "" && isp == "" {
		return nil, errors.New("未查询到归属信息")
	}
	return &Record{
		IP:       ip,
		Location: loc,
		ISP:      isp,
	}, nil
}
