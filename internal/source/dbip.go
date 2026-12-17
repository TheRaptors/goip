package source

import (
	"context"
	"errors"
)

type dbIPSource struct{}

func (*dbIPSource) Name() string        { return "db-ip" }
func (*dbIPSource) Site() string        { return "https://db-ip.com" }
func (*dbIPSource) Description() string { return "英文，国家/省/市（无运营商信息）" }
func (*dbIPSource) Default() bool       { return false }

type dbIPResp struct {
	IPAddress   string `json:"ipAddress"`
	CountryCode string `json:"countryCode"`
	CountryName string `json:"countryName"`
	StateProv   string `json:"stateProv"`
	City        string `json:"city"`
	Error       string `json:"error"`
}

func (*dbIPSource) Query(ctx context.Context, ip string, opt Options) (*Record, error) {
	var resp dbIPResp
	if err := fetchJSON(ctx, "https://api.db-ip.com/v2/free/"+ip, "", &resp); err != nil {
		return nil, err
	}
	if resp.Error != "" {
		return nil, errors.New(resp.Error)
	}
	if resp.IPAddress == "" {
		return nil, errors.New("响应中缺少 IP 信息")
	}
	return &Record{
		IP:          resp.IPAddress,
		Country:     resp.CountryName,
		CountryCode: resp.CountryCode,
		Region:      resp.StateProv,
		City:        resp.City,
	}, nil
}
