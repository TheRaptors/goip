package source

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type fakeRT struct {
	handler  func(*http.Request) (*http.Response, error)
	requests []*http.Request
}

func (f *fakeRT) RoundTrip(req *http.Request) (*http.Response, error) {
	f.requests = append(f.requests, req)
	return f.handler(req)
}

// withFakeHTTP 用假的 Transport 替换全局 httpClient，拦截所有请求。
func withFakeHTTP(t *testing.T, handler func(*http.Request) (*http.Response, error)) *fakeRT {
	t.Helper()
	rt := &fakeRT{handler: handler}
	old := httpClient
	httpClient = &http.Client{Transport: rt}
	t.Cleanup(func() { httpClient = old })
	return rt
}

func respond(status int, body string) func(*http.Request) (*http.Response, error) {
	return func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Status:     http.StatusText(status),
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	}
}

func TestIPSBSource(t *testing.T) {
	rt := withFakeHTTP(t, respond(200, `{
		"ip":"8.8.8.8","country":"United States","country_code":"US","region":"California",
		"city":"Mountain View","asn":15169,"asn_organization":"Google LLC",
		"isp":"Google","organization":"Google","latitude":37.751,"longitude":-97.822,
		"timezone":"America/Chicago"
	}`))
	r, err := (&ipSBSource{}).Query(context.Background(), "8.8.8.8", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.ASN != "AS15169" || r.ASName != "Google LLC" || r.City != "Mountain View" || r.Timezone != "America/Chicago" {
		t.Errorf("unexpected record: %+v", r)
	}
	if r.Latitude == nil || *r.Latitude != 37.751 {
		t.Errorf("latitude not parsed: %+v", r.Latitude)
	}
	want := "United States California Mountain View | AS15169 Google LLC"
	if got := r.Display(); got != want {
		t.Errorf("Display() = %q, want %q", got, want)
	}
	if got := rt.requests[0].URL.String(); got != "https://api.ip.sb/geoip/8.8.8.8" {
		t.Errorf("unexpected url: %s", got)
	}
}

func TestIPinfoSource(t *testing.T) {
	rt := withFakeHTTP(t, respond(200, `{
		"ip":"8.8.8.8","hostname":"dns.google","city":"Mountain View","region":"California",
		"country":"US","loc":"38.0088,-122.1175","org":"AS15169 Google LLC",
		"postal":"94043","timezone":"America/Los_Angeles"
	}`))
	r, err := (&ipinfoSource{}).Query(context.Background(), "8.8.8.8", Options{IPInfoToken: "tok123"})
	if err != nil {
		t.Fatal(err)
	}
	if r.ASN != "AS15169" || r.ASName != "Google LLC" || r.Hostname != "dns.google" || r.CountryCode != "US" {
		t.Errorf("unexpected record: %+v", r)
	}
	if r.Latitude == nil || *r.Latitude != 38.0088 || *r.Longitude != -122.1175 {
		t.Errorf("loc not parsed: %v %v", r.Latitude, r.Longitude)
	}
	want := "US California Mountain View | AS15169 Google LLC | 主机名: dns.google"
	if got := r.Display(); got != want {
		t.Errorf("Display() = %q, want %q", got, want)
	}
	if q := rt.requests[0].URL.Query(); q.Get("token") != "tok123" {
		t.Errorf("token not passed: %s", rt.requests[0].URL.String())
	}
}

func TestIPinfoRateLimited(t *testing.T) {
	withFakeHTTP(t, respond(406, ""))
	_, err := (&ipinfoSource{}).Query(context.Background(), "8.8.8.8", Options{})
	if err == nil || !strings.Contains(err.Error(), "限流") {
		t.Errorf("expected rate limit error, got %v", err)
	}
}

func TestIPinfoBogon(t *testing.T) {
	withFakeHTTP(t, respond(200, `{"ip":"10.0.0.1","bogon":true}`))
	_, err := (&ipinfoSource{}).Query(context.Background(), "10.0.0.1", Options{})
	if err == nil || !strings.Contains(err.Error(), "bogon") {
		t.Errorf("expected bogon error, got %v", err)
	}
}

func TestCipccSourcePlainText(t *testing.T) {
	body := "IP\t: 8.8.8.8\n地址\t: 美国 加利福尼亚州 圣克拉拉\n运营商\t: 谷歌公司DNS服务器\n\n数据二\t: 美国 加利福尼亚州 圣克拉拉 | 谷歌公司DNS服务器\n数据三\t: United States California | Google LLC\nURL\t: http://www.cip.cc/8.8.8.8\n"
	rt := withFakeHTTP(t, respond(200, body))
	r, err := (&cipccSource{}).Query(context.Background(), "8.8.8.8", Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := "美国 加利福尼亚州 圣克拉拉 | 谷歌公司DNS服务器"
	if got := r.Display(); got != want {
		t.Errorf("Display() = %q, want %q", got, want)
	}
	if r.Extra["数据三"] != "United States California | Google LLC" {
		t.Errorf("extra not parsed: %+v", r.Extra)
	}
	if ua := rt.requests[0].Header.Get("User-Agent"); !strings.HasPrefix(ua, "curl/") {
		t.Errorf("cip.cc requires curl UA, got %q", ua)
	}
}

func TestCipccSourceHTML(t *testing.T) {
	body := `<html><body><div><pre>
IP	: 1.1.1.1
地址	: 澳大利亚
运营商	: APNIC

数据二	: 澳大利亚 | APNIC
</pre></div></body></html>`
	withFakeHTTP(t, respond(200, body))
	r, err := (&cipccSource{}).Query(context.Background(), "1.1.1.1", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Location != "澳大利亚" || r.ISP != "APNIC" {
		t.Errorf("unexpected record: %+v", r)
	}
	if r.Extra["数据二"] != "澳大利亚 | APNIC" {
		t.Errorf("extra = %+v", r.Extra)
	}
}

func TestCipccNotSupported(t *testing.T) {
	withFakeHTTP(t, respond(404, "404 Not Found"))
	_, err := (&cipccSource{}).Query(context.Background(), "2001:4860:4860::8888", Options{})
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("expected 404 error, got %v", err)
	}
}

func TestIPAPISource(t *testing.T) {
	rt := withFakeHTTP(t, respond(200, `{
		"status":"success","country":"美国","countryCode":"US","regionName":"弗吉尼亚州",
		"city":"Ashburn","zip":"20149","lat":39.03,"lon":-77.5,
		"timezone":"America/New_York","isp":"Google LLC","org":"Google Public DNS",
		"as":"AS15169 Google LLC","query":"8.8.8.8"
	}`))
	r, err := (&ipAPISource{}).Query(context.Background(), "8.8.8.8", Options{Lang: "zh-CN"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Country != "美国" || r.Region != "弗吉尼亚州" || r.ASN != "AS15169" || r.Org != "Google Public DNS" {
		t.Errorf("unexpected record: %+v", r)
	}
	want := "美国 弗吉尼亚州 Ashburn | AS15169 Google LLC / Google Public DNS"
	if got := r.Display(); got != want {
		t.Errorf("Display() = %q, want %q", got, want)
	}
	u := rt.requests[0].URL
	if u.Scheme != "http" || u.Query().Get("lang") != "zh-CN" || !strings.Contains(u.Query().Get("fields"), "org") {
		t.Errorf("unexpected url: %s", u.String())
	}
}

func TestIPAPIFailure(t *testing.T) {
	withFakeHTTP(t, respond(200, `{"status":"fail","message":"private range","query":"10.0.0.1"}`))
	_, err := (&ipAPISource{}).Query(context.Background(), "10.0.0.1", Options{})
	if err == nil || !strings.Contains(err.Error(), "私有地址") {
		t.Errorf("expected translated error, got %v", err)
	}
}

func TestIPWhoisSource(t *testing.T) {
	withFakeHTTP(t, respond(200, `{
		"ip":"8.8.8.8","success":true,"type":"IPv4","country":"美国","country_code":"US",
		"region":"加利福尼亚州","city":"聖荷西","postal":"95025","latitude":37.33,"longitude":-121.89,
		"connection":{"asn":15169,"org":"Google LLC","isp":"Google LLC","domain":"google.com"},
		"timezone":{"id":"America/Los_Angeles"}
	}`))
	r, err := (&ipwhoisSource{}).Query(context.Background(), "8.8.8.8", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.ASN != "AS15169" || r.ASName != "Google LLC" || r.Timezone != "America/Los_Angeles" {
		t.Errorf("unexpected record: %+v", r)
	}
	want := "美国 加利福尼亚州 聖荷西 | AS15169 Google LLC"
	if got := r.Display(); got != want {
		t.Errorf("Display() = %q, want %q", got, want)
	}
}

func TestIPWhoisFailure(t *testing.T) {
	withFakeHTTP(t, respond(200, `{"success":false,"message":"invalid IP address"}`))
	_, err := (&ipwhoisSource{}).Query(context.Background(), "x", Options{})
	if err == nil || !strings.Contains(err.Error(), "invalid IP address") {
		t.Errorf("expected error, got %v", err)
	}
}

func TestDBIPSource(t *testing.T) {
	withFakeHTTP(t, respond(200, `{"ipAddress":"8.8.8.8","countryCode":"US","countryName":"United States","stateProv":"California","city":"Mountain View"}`))
	r, err := (&dbIPSource{}).Query(context.Background(), "8.8.8.8", Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := "United States California Mountain View"
	if got := r.Display(); got != want {
		t.Errorf("Display() = %q, want %q", got, want)
	}
}

func TestRDAPSource(t *testing.T) {
	body := `{
		"handle":"1.1.1.0 - 1.1.1.255","name":"APNIC-LABS","type":"ASSIGNED PORTABLE",
		"country":"AU","startAddress":"1.1.1.0","endAddress":"1.1.1.255",
		"entities":[
			{"roles":["registrant"],"handle":"ORG-ARAD1-AP","vcardArray":["vcard",[
				["version",{},"text","4.0"],
				["fn",{},"text","APNIC Research and Development"]
			]]},
			{"roles":["abuse"],"handle":"IRT-APNICRANDNET-AU","vcardArray":["vcard",[
				["version",{},"text","4.0"],
				["fn",{},"text","IRT-APNICRANDNET-AU"],
				["email",{},"text","helpdesk@apnic.net"]
			]]}
		],
		"events":[{"eventAction":"registration","eventDate":"2011-08-10T23:12:35Z"}]
	}`
	rt := withFakeHTTP(t, respond(200, body))
	r, err := (&rdapSource{}).Query(context.Background(), "1.1.1.1", Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := "APNIC-LABS | 1.1.1.0 - 1.1.1.255 | AU | ASSIGNED PORTABLE | 注册人: APNIC Research and Development | 滥用联系: helpdesk@apnic.net | 注册: 2011-08-10"
	if got := r.Display(); got != want {
		t.Errorf("Display() = %q, want %q", got, want)
	}
	if r.Org != "APNIC Research and Development" || r.CountryCode != "AU" {
		t.Errorf("unexpected record: %+v", r)
	}
	if got := rt.requests[0].URL.String(); got != "https://rdap.org/ip/1.1.1.1" {
		t.Errorf("unexpected url: %s", got)
	}
}

func TestRDAPNotFound(t *testing.T) {
	withFakeHTTP(t, respond(404, `{"errorCode":404,"title":"Not Found"}`))
	_, err := (&rdapSource{}).Query(context.Background(), "x", Options{})
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("expected 404 error, got %v", err)
	}
}

func TestFriendlyError(t *testing.T) {
	if got := FriendlyError(context.DeadlineExceeded); got != "请求超时" {
		t.Errorf("got %q", got)
	}
	if got := FriendlyError(errors.New("boom")); got != "boom" {
		t.Errorf("got %q", got)
	}
}

const cloudflare403Body = `{"type":"https://developers.cloudflare.com/support/troubleshooting/http-status-codes/cloudflare-1xxx-errors/error-1010/","title":"Error 1010: Access denied","status":403,"detail":"The owner of this website (ipwho.is) has banned your access based on your browser's signature (a6b5).","error_code":1010,"error_name":"browser_signature_banned"}`

const ipsbOKBody = `{"ip":"8.8.8.8","country":"United States","country_code":"US","region":"California","city":"Mountain View","asn":15169,"asn_organization":"Google LLC","isp":"Google"}`

func TestHTTPErrorSummaryCloudflare(t *testing.T) {
	withFakeHTTP(t, respond(403, cloudflare403Body))
	_, err := (&ipSBSource{}).Query(context.Background(), "8.8.8.8", Options{})
	if err == nil {
		t.Fatal("expected error")
	}
	if msg := FriendlyError(err); msg != "HTTP 403" {
		t.Errorf("403 message = %q, want %q", msg, "HTTP 403")
	}
}

func TestHTTPErrorSummaryGeneric(t *testing.T) {
	withFakeHTTP(t, respond(429, cloudflare403Body))
	_, err := (&ipSBSource{}).Query(context.Background(), "8.8.8.8", Options{})
	if err == nil {
		t.Fatal("expected error")
	}
	if msg := FriendlyError(err); msg != "HTTP 429 请求被限流（可稍后重试）" {
		t.Errorf("got %q", msg)
	}

	withFakeHTTP(t, respond(503, "<html><head><title>Service Unavailable</title></head></html>"))
	_, err = (&ipSBSource{}).Query(context.Background(), "8.8.8.8", Options{})
	if err == nil {
		t.Fatal("expected error")
	}
	if msg := FriendlyError(err); msg != "HTTP 503 服务端错误（可稍后重试）" {
		t.Errorf("got %q", msg)
	}

	withFakeHTTP(t, respond(418, "something odd"))
	_, err = (&ipSBSource{}).Query(context.Background(), "8.8.8.8", Options{})
	if err == nil || FriendlyError(err) != "HTTP 418: something odd" {
		t.Errorf("got %v", err)
	}
}

func TestQueryAllRetriesOnTransientHTTPError(t *testing.T) {
	var calls int
	withFakeHTTP(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return respond(403, cloudflare403Body)(req)
		}
		return respond(200, ipsbOKBody)(req)
	})
	res := QueryAll(context.Background(), "8.8.8.8", []Source{&ipSBSource{}}, Options{}, 2*time.Second)
	if len(res) != 1 || !res[0].OK {
		t.Fatalf("expected success after retry, got %+v", res)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

func TestQueryAllRetriesAfterTimeout(t *testing.T) {
	var calls int
	withFakeHTTP(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
		return respond(200, ipsbOKBody)(req)
	})
	res := QueryAll(context.Background(), "8.8.8.8", []Source{&ipSBSource{}}, Options{}, 300*time.Millisecond)
	if len(res) != 1 || !res[0].OK {
		t.Fatalf("expected success after timeout retry, got %+v", res)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

func TestQueryAllNoRetryOnPermanentError(t *testing.T) {
	rt := withFakeHTTP(t, respond(404, "404 Not Found"))
	res := QueryAll(context.Background(), "2001:4860:4860::8888", []Source{&cipccSource{}}, Options{}, 2*time.Second)
	if len(res) != 1 || res[0].OK {
		t.Fatalf("expected failure, got %+v", res)
	}
	if len(rt.requests) != 1 {
		t.Errorf("requests = %d, want 1 (404 should not be retried)", len(rt.requests))
	}
	if !strings.Contains(res[0].Error, "404") || !strings.Contains(res[0].Error, "IPv6") {
		t.Errorf("unexpected error: %q", res[0].Error)
	}
}

func TestDisplayNoData(t *testing.T) {
	r := &Record{IP: "1.2.3.4"}
	if got := r.Display(); got != "（无数据）" {
		t.Errorf("got %q", got)
	}
	r2 := &Record{Location: "中国 广东 深圳", ISP: "电信"}
	if got := r2.Display(); got != "中国 广东 深圳 | 电信" {
		t.Errorf("got %q", got)
	}
}

func TestSplitASN(t *testing.T) {
	asn, name := splitASN("AS4134 CHINANET BACKBONE")
	if asn != "AS4134" || name != "CHINANET BACKBONE" {
		t.Errorf("splitASN = %q, %q", asn, name)
	}
	asn, name = splitASN("not-an-asn")
	if asn != "" || name != "not-an-asn" {
		t.Errorf("splitASN = %q, %q", asn, name)
	}
}

func TestZXINCSource(t *testing.T) {
	rt := withFakeHTTP(t, respond(200, `{"code":0,"data":{
		"location":"美国–加利福尼亚州–圣克拉拉–山景城 谷歌公司DNS服务器",
		"country":"美国–加利福尼亚州–圣克拉拉–山景城",
		"local":"谷歌公司DNS服务器"
	}}`))
	r, err := (&zxincSource{}).Query(context.Background(), "8.8.8.8", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Location != "美国 加利福尼亚州 圣克拉拉 山景城" || r.ISP != "谷歌公司DNS服务器" {
		t.Errorf("unexpected record: %+v", r)
	}
	if got := r.Display(); got != "美国 加利福尼亚州 圣克拉拉 山景城 | 谷歌公司DNS服务器" {
		t.Errorf("Display() = %q", got)
	}
	if got := rt.requests[0].URL.String(); got != "https://ip.zxinc.org/api.php?type=json&ip=8.8.8.8" {
		t.Errorf("unexpected url: %s", got)
	}
}

func TestZXINCFailure(t *testing.T) {
	withFakeHTTP(t, respond(200, `{"code":1,"msg":"rate limited"}`))
	_, err := (&zxincSource{}).Query(context.Background(), "8.8.8.8", Options{})
	if err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Errorf("expected error, got %v", err)
	}
}

func TestZXINCSourceIPv6(t *testing.T) {
	withFakeHTTP(t, respond(200, `{"code":0,"data":{"country":"全球任播地址","local":"阿里云计算有限公司\t公共DNS服务器"}}`))
	r, err := (&zxincSource{}).Query(context.Background(), "2400:3200::1", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Location != "全球任播地址" || r.ISP != "阿里云计算有限公司 公共DNS服务器" {
		t.Errorf("unexpected record: %+v", r)
	}
}

func TestParseCipcc(t *testing.T) {
	text := "IP : 1.2.3.4\n地址 ：中国 北京\n运营商: 联通\n"
	got := parseCipcc(text)
	if got["IP"] != "1.2.3.4" || got["地址"] != "中国 北京" || got["运营商"] != "联通" {
		t.Errorf("parseCipcc = %+v", got)
	}
}
