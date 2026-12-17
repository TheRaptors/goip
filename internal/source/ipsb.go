package source

import (
	"context"
	"errors"
	"fmt"
)

type ipSBSource struct{}

func (*ipSBSource) Name() string        { return "ip.sb" }
func (*ipSBSource) Site() string        { return "https://ip.sb" }
func (*ipSBSource) Description() string { return "GeoIP JSON，含 ASN、ISP、组织、时区" }
func (*ipSBSource) Default() bool       { return true }

type ipsbResp struct {
	IP              string  `json:"ip"`
	Country         string  `json:"country"`
	CountryCode     string  `json:"country_code"`
	Region          string  `json:"region"`
	City            string  `json:"city"`
	ASN             int     `json:"asn"`
	ASNOrganization string  `json:"asn_organization"`
	ISP             string  `json:"isp"`
	Organization    string  `json:"organization"`
	Latitude        float64 `json:"latitude"`
	Longitude       float64 `json:"longitude"`
	Timezone        string  `json:"timezone"`
}

func (*ipSBSource) Query(ctx context.Context, ip string, opt Options) (*Record, error) {
	var resp ipsbResp
	if err := fetchJSON(ctx, "https://api.ip.sb/geoip/"+ip, "", &resp); err != nil {
		return nil, err
	}
	if resp.IP == "" {
		return nil, errors.New("响应中缺少 IP 信息")
	}
	r := &Record{
		IP:          resp.IP,
		Country:     resp.Country,
		CountryCode: resp.CountryCode,
		Region:      resp.Region,
		City:        resp.City,
		ISP:         resp.ISP,
		Org:         resp.Organization,
		ASName:      resp.ASNOrganization,
		Timezone:    resp.Timezone,
	}
	if resp.ASN > 0 {
		r.ASN = fmt.Sprintf("AS%d", resp.ASN)
	}
	if resp.Latitude != 0 || resp.Longitude != 0 {
		r.Latitude = floatPtr(resp.Latitude)
		r.Longitude = floatPtr(resp.Longitude)
	}
	return r, nil
}
