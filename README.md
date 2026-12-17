# goip

在线 IP 归属信息查询工具（Go 编写）。与 [nali](https://github.com/zu1k/nali) 使用本地 IP 数据库不同，goip 每次查询都**实时请求多个在线数据源**，避免本地库更新不及时、数据不准确的问题；同时并发查询多个来源，交叉比对结果。

## 特性

- 多数据源并发查询：`ip.sb`、`ipinfo.io`、`zxinc`、`ip-api.com`、`ipwho.is`、`cip.cc`、`db-ip`、`rdap`（默认启用前 5 个，`cip.cc` 因频繁超时已移出默认，可用 `-s cip.cc` 启用）；单个来源失败/超时不影响其他来源；对超时、网络抖动及 403/429/5xx 自动重试一次
- `zxinc` / `ip-api.com` / `ipwho.is`（以及可选的 `cip.cc`）提供中文归属地；`rdap` 提供权威注册归属（网络名、号段、注册人、滥用联系）
- 不传参数时自动探测**本机公网 IP** 并查询（探测源：`ifconfig.me`、`ip.sb`、`ipinfo.io`，可发现代理/分流导致的出口不一致）
- 兼容 nali 的使用习惯：支持从管道/文本中自动提取 IPv4/IPv6（如 `dig`、`nslookup`、日志输出）
- 终端对齐表格输出：CJK 宽字符对齐、长文本自动折行、彩色高亮，失败来源红色跨列提示；`-j` 输出 JSON
- 支持传入域名（自动解析后查询）、`-s` 选择数据源、按来源设置超时
- 无本地数据库、无需配置文件；唯一第三方依赖是 `fatih/color`（终端着色）

## 目录结构

```text
goip/
├── main.go                     # 入口：调用 cmd.Execute
├── goip.exe                    # Windows 可执行文件
├── goip                        # WSL / Linux (x86_64) 可执行文件
├── Makefile                    # 多平台构建 / 测试
├── vendor/                     # 依赖源码（fatih/color），保证离线可构建
├── cmd/
│   ├── root.go                 # 子命令、选项解析、查询流程
│   ├── render.go               # 结果表格构建、JSON 输出
│   ├── table.go                # 终端表格渲染（CJK 宽度对齐 / 自动折行 / 跨列）
│   ├── root_test.go
│   └── table_test.go
└── internal/
    ├── iputil/
    │   ├── iputil.go           # IP 解析、从文本提取 IP、域名解析
    │   └── iputil_test.go
    └── source/
        ├── source.go           # Source 接口、数据源注册表与别名
        ├── record.go           # 统一结果 Record 及展示格式
        ├── http.go             # HTTP 客户端与请求封装
        ├── query.go            # 并发查询各数据源（QueryAll）
        ├── reflect.go          # 本机公网 IP 探测（ifconfig.me / ip.sb / ipinfo.io）
        ├── ipsb.go / ipinfo.go / zxinc.go / ipapi.go / ipwhois.go / cipcc.go / dbip.go / rdap.go
        └── source_test.go
```

## 构建

需要 Go 1.21+（纯 Go 实现，无 CGO，可直接交叉编译）。

```bash
# Windows 可执行文件 goip.exe
go build -o goip.exe .

# WSL / Linux 可执行文件 goip（ELF x86_64）
GOOS=linux GOARCH=amd64 go build -o goip .

# 或用 Makefile 一次构建两个平台
make build            # 等价于 build-windows + build-linux
make build-linux      # 只构建 WSL/Linux 版本
make build-linux-arm64
```

依赖已通过 `go mod vendor` 放入 `vendor/`，Windows 和 WSL 下都不需要联网下载依赖即可构建（如需更新依赖：`go mod tidy && go mod vendor`）。

WSL 中使用：

```bash
./goip 8.8.8.8
# 若从 /mnt/c 挂载盘执行提示无权限：chmod +x ./goip
```

`go install .` 也可以安装到 `$GOPATH/bin`（在 WSL 内执行会得到 Linux 版本）。

推送到 GitHub 后，[`.github/workflows/release.yml`](.github/workflows/release.yml) 会在每次提交时自动交叉编译 `goip-linux-amd64`、`goip-windows-amd64.exe`、`goip-macos-amd64`（附 `SHA256SUMS.txt`），并以当天日期为版本号（如 `v2026.12.17`）创建/更新 GitHub Release。

## 用法

```text
goip [选项] <IP|域名|文本>...   查询指定 IP；文本中的 IP 会被自动提取，域名会先解析
goip [选项] < 文件或管道         逐行读取输入并提取 IP 查询
goip myip [选项]                 探测本机公网 IP 并查询归属
goip sources                     列出所有数据源

选项:
  -s, --source <名称,...>   指定数据源，逗号分隔；all 表示全部
                            默认: ip.sb,ipinfo.io,zxinc,ip-api.com,ipwho.is
                            可选: ip.sb, ipinfo.io, zxinc, ip-api.com, ipwho.is, cip.cc, db-ip, rdap
  -j, --json                以 JSON 格式输出
  -t, --timeout <秒>        单个数据源的请求超时（默认 8）
      --lang <语言>         ip-api.com / ipwho.is 的返回语言（默认 zh-CN，可设为 en）
      --ipinfo-token <tok>  ipinfo.io API token（也可用环境变量 IPINFO_TOKEN）
  -v, --version             显示版本
  -h, --help                显示帮助
```

选项可以写在 IP 前后任意位置（如 `goip 8.8.8.8 -s ip.sb` 或 `goip -s ip.sb 8.8.8.8`）。

### 示例

查询单个 IP（默认数据源）：

```console
$ goip 8.8.8.8
8.8.8.8
┌────────────┬────────────────────────────────────────┬────────────────────────────────────────┬────────────────────┐
│ 数据源     │ 归属地                                 │ 运营商 / 组织                          │ 备注               │
├────────────┼────────────────────────────────────────┼────────────────────────────────────────┼────────────────────┤
│ ip.sb      │ United States California Mountain View │ AS15169 Google LLC                     │ -                  │
├────────────┼────────────────────────────────────────┼────────────────────────────────────────┼────────────────────┤
│ ipinfo.io  │ US California Mountain View            │ AS15169 Google LLC                     │ 主机名: dns.google │
├────────────┼────────────────────────────────────────┼────────────────────────────────────────┼────────────────────┤
│ zxinc      │ 美国 加利福尼亚州 圣克拉拉 山景城      │ 谷歌公司DNS服务器                      │ -                  │
├────────────┼────────────────────────────────────────┼────────────────────────────────────────┼────────────────────┤
│ ip-api.com │ 美国 弗吉尼亚州 Ashburn                │ AS15169 Google LLC / Google Public DNS │ -                  │
├────────────┼────────────────────────────────────────┼────────────────────────────────────────┼────────────────────┤
│ ipwho.is   │ 美国 加利福尼亚州 聖荷西               │ AS15169 Google LLC                     │ -                  │
└────────────┴────────────────────────────────────────┴────────────────────────────────────────┴────────────────────┘
```

使用全部数据源（`-s all`，含可选的 `cip.cc`、`db-ip`、`rdap`）：

```console
$ goip -s all 1.1.1.1
1.1.1.1
┌────────────┬────────────────────────────────────┬──────────────────────────────────────────┬────────────────────────────────┐
│ 数据源     │ 归属地                             │ 运营商 / 组织                            │ 备注                           │
├────────────┼────────────────────────────────────┼──────────────────────────────────────────┼────────────────────────────────┤
│ ip.sb      │ Australia New South Wales Sydney   │ AS13335 Cloudflare, Inc.                 │ -                              │
├────────────┼────────────────────────────────────┼──────────────────────────────────────────┼────────────────────────────────┤
│ ipinfo.io  │ AU Queensland Brisbane             │ AS13335 Cloudflare, Inc.                 │ 主机名: one.one.one.one        │
├────────────┼────────────────────────────────────┼──────────────────────────────────────────┼────────────────────────────────┤
│ zxinc      │ 澳大利亚                           │ APNIC/CloudFlare公共DNS服务器            │ -                              │
├────────────┼────────────────────────────────────┼──────────────────────────────────────────┼────────────────────────────────┤
│ ip-api.com │ 澳大利亞 Queensland South Brisbane │ AS13335 Cloudflare, Inc. / APNIC and     │ -                              │
│            │                                    │ Cloudflare DNS Resolver project          │                                │
├────────────┼────────────────────────────────────┼──────────────────────────────────────────┼────────────────────────────────┤
│ ipwho.is   │ 澳大利亚 昆士蘭州 布里斯班         │ AS13335 Apnic Research And Development / │ -                              │
│            │                                    │ Cloudflare, Inc.                         │                                │
├────────────┼────────────────────────────────────┼──────────────────────────────────────────┼────────────────────────────────┤
│ cip.cc     │ ✗ 请求超时                                                                                                     │
├────────────┼────────────────────────────────────┼──────────────────────────────────────────┼────────────────────────────────┤
│ db-ip      │ Australia New South Wales Sydney   │ -                                        │ -                              │
├────────────┼────────────────────────────────────┼──────────────────────────────────────────┼────────────────────────────────┤
│ rdap       │ AU                                 │ APNIC Research and Development           │ 网络: APNIC-LABS · 号段:       │
│            │                                    │                                          │ 1.1.1.0 - 1.1.1.255 · ASSIGNED │
│            │                                    │                                          │ PORTABLE · 注册: 2011-08-10 ·  │
│            │                                    │                                          │ 滥用: helpdesk@apnic.net       │
└────────────┴────────────────────────────────────┴──────────────────────────────────────────┴────────────────────────────────┘
```

失败的数据源会在表格中跨列以红色显示错误，不影响其他来源：

```console
$ goip -s ip.sb,cip.cc 8.8.8.8
8.8.8.8
┌────────┬────────────────────────────────────────┬────────────────────┬──────┐
│ 数据源 │ 归属地                                 │ 运营商 / 组织      │ 备注 │
├────────┼────────────────────────────────────────┼────────────────────┼──────┤
│ ip.sb  │ United States California Mountain View │ AS15169 Google LLC │ -    │
├────────┼────────────────────────────────────────┼────────────────────┼──────┤
│ cip.cc │ ✗ 请求超时                                                         │
└────────┴────────────────────────────────────────┴────────────────────┴──────┘
```

常用组合：

```bash
goip -s zxinc,ip-api.com,ipwho.is 223.5.5.5     # 只要中文来源
goip example.com                                  # 域名先解析再查询
goip -j 8.8.8.8                                   # JSON 输出（便于 jq 处理）
echo "connect 8.8.8.8:443 failed" | goip          # 从文本/日志中提取 IP
dig nali.zu1k.com +short | goip                   # 配合 dig / nslookup
cat ips.txt | goip -j > result.json               # 批量查询（同一次运行内相同 IP 会缓存，不重复请求）
goip myip                                         # 本机公网 IP 及其归属
goip sources                                      # 查看数据源列表
```

`goip myip` 示例（多个探测源结果不一致时会列出全部并提示）：

```console
$ goip myip
各探测源返回的公网 IP 不一致（可能存在代理或分流）:
  ifconfig.me  116.25.93.136
  ip.sb        116.25.92.172
  ipinfo.io    116.25.92.172
使用第一个结果: 116.25.93.136

116.25.93.136
┌───────────┬──────────────────────────┬─────────────────────────────────┬──────┐
│ 数据源    │ 归属地                   │ 运营商 / 组织                   │ 备注 │
├───────────┼──────────────────────────┼─────────────────────────────────┼──────┤
│ ip.sb     │ China Guangdong Shenzhen │ AS4134 Chinanet / China Telecom │ -    │
├───────────┼──────────────────────────┼─────────────────────────────────┼──────┤
│ ipinfo.io │ CN Guangdong Guangzhou   │ AS4134 CHINANET BACKBONE        │ -    │
└───────────┴──────────────────────────┴─────────────────────────────────┴──────┘
```

## 数据源

| 名称 | 默认 | 接口 | 说明 |
| --- | --- | --- | --- |
| `ip.sb` | 是 | `https://api.ip.sb/geoip/{ip}` | GeoIP JSON，含 ASN、ISP、组织、时区、经纬度；支持 IPv6 |
| `ipinfo.io` | 是 | `https://ipinfo.io/{ip}/json` | 含主机名、ASN/组织；未认证有频率限制，可配 `--ipinfo-token` 或 `IPINFO_TOKEN` |
| `zxinc` | 是 | `https://ip.zxinc.org/api.php?type=json&ip={ip}` | 中文归属地/运营商；支持 IPv4/IPv6；替代原默认的 `cip.cc` |
| `cip.cc` | 否 | `https://www.cip.cc/{ip}` | 中文归属地/运营商，附带数据二/数据三；**不支持 IPv6**；近期频繁超时，默认不启用，可用 `-s cip.cc` 启用 |
| `ip-api.com` | 是 | `http://ip-api.com/json/{ip}?lang=zh-CN` | 中文，含 ISP/Org/ASN；免费版仅支持 HTTP、限 45 次/分钟、不可商用 |
| `ipwho.is` | 是 | `https://ipwho.is/{ip}?lang=zh-CN` | 中文，含 ASN、组织、时区；HTTPS 免费 |
| `db-ip` | 否 | `https://api.db-ip.com/v2/free/{ip}` | 英文，国家/省/市（无运营商信息） |
| `rdap` | 否 | `https://rdap.org/ip/{ip}` | 权威 WHOIS(RDAP) 注册归属：网络名/号段/注册类型/注册人/滥用联系/注册时间；`rdap.org` 会跳转到对应 RIR，部分网络环境可能不可达 |

本机 IP 探测源（`goip myip`）：`ifconfig.me`（`https://ifconfig.me/ip`）、`ip.sb`、`ipinfo.io`。

> `ifconfig.me` 没有按指定 IP 查询的接口（只回显请求者自己的 IP），因此它只用于本机 IP 探测，不参与任意 IP 查询。

`-s` 支持别名：`ipsb`、`ipinfo`、`cip`、`ipapi`、`ipwhois`、`dbip`、`whois`（= rdap）。

## JSON 输出

`-j` 输出一个数组，每个元素对应一个被查询的 IP（域名查询时带 `query` 字段）：

```json
[
  {
    "ip": "8.8.8.8",
    "results": [
      {
        "source": "ip.sb",
        "ok": true,
        "latency_ms": 320,
        "data": {
          "ip": "8.8.8.8",
          "country": "United States",
          "country_code": "US",
          "region": "California",
          "city": "Mountain View",
          "isp": "Google",
          "org": "Google",
          "asn": "AS15169",
          "as_name": "Google LLC",
          "timezone": "America/Chicago",
          "latitude": 37.751,
          "longitude": -97.822
        }
      },
      {
        "source": "rdap",
        "ok": true,
        "latency_ms": 870,
        "data": {
          "ip": "8.8.8.8",
          "country": "US",
          "country_code": "US",
          "org": "Google LLC",
          "extra": { "network": "GOGL", "range": "8.8.8.0 - 8.8.8.255", "registered": "2023-12-28" }
        }
      },
      { "source": "ipwho.is", "ok": false, "latency_ms": 8000, "error": "请求超时" }
    ]
  }
]
```

`myip -j` 额外包含 `reflectors` 数组（各探测源的结果与耗时）。

## 注意事项

- 所有数据源均为免费公共接口，有各自的频率限制（尤其是 `ip-api.com` 45 次/分钟、`ipinfo.io` 未认证请求、`db-ip` 每日额度）。批量查询大量 IP 时请适当控制速度，失败来源会以 `✗ 错误信息` 展示而不影响其他来源。
- 部分站点（如 `cip.cc`，以及 Cloudflare 防护下的 `ip.sb`/`ipwho.is`/`rdap.org`）在短时间高频请求后可能超时或返回 403。工具会自动重试一次，403 直接显示为 `HTTP 403`，其他错误页也会压缩成简短提示（如 `HTTP 503 服务端错误（可稍后重试）`）；若仍失败，稍后再试、调大 `-t` 或用 `-s` 跳过该来源即可。`cip.cc` 已因此移出默认数据源，由 `zxinc` 替代。
- 不同数据源的数据库精度不同，结果存在差异属正常现象，多源对比正是本工具的用途。`ip-api.com` 免费版仅允许非商业用途。
- 查询目标 IP 总是经过 `netip.ParseAddr` 严格校验，请求的域名固定为上述内置数据源，不存在任意 URL 请求。
- 默认超时 8 秒；网络对某些源（如 `ipinfo.io`、`rdap` 的部分 RIR）不通畅时可用 `-s` 跳过或调大 `-t`。

## 测试

```bash
go test ./...
```

单元测试按包组织（`cmd`、`internal/iputil`、`internal/source`），通过假的 HTTP Transport 模拟各数据源响应，不依赖外网。
