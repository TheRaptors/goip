// Package cmd 实现 goip 的命令行入口、参数解析与结果输出。
package cmd

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"goip/internal/iputil"
	"goip/internal/source"
)

type cliConfig struct {
	sourceSpec  string
	asJSON      bool
	timeout     time.Duration
	lang        string
	ipinfoToken string
}

type target struct {
	IP     string
	Query  string // 通过域名解析得到时记录原始域名
	Header string // 终端展示用的标题
}

type engine struct {
	sources []source.Source
	opt     source.Options
	timeout time.Duration
	cache   map[string][]source.Result
}

// Execute 运行命令行程序并返回退出码。
func Execute(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return run(args, stdin, stdout, stderr)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	sub := ""
	if len(args) > 0 {
		switch args[0] {
		case "myip", "ip":
			sub, args = "myip", args[1:]
		case "sources":
			sub, args = "sources", args[1:]
		case "help":
			printUsage(stdout)
			return 0
		case "version":
			fmt.Fprintf(stdout, "goip %s\n", source.Version)
			return 0
		}
	}

	fs := flag.NewFlagSet("goip", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var cfg cliConfig
	var timeoutSec float64
	var showVersion, showHelp bool
	fs.StringVar(&cfg.sourceSpec, "s", "", "")
	fs.StringVar(&cfg.sourceSpec, "source", "", "")
	fs.BoolVar(&cfg.asJSON, "j", false, "")
	fs.BoolVar(&cfg.asJSON, "json", false, "")
	fs.Float64Var(&timeoutSec, "t", 8, "")
	fs.Float64Var(&timeoutSec, "timeout", 8, "")
	fs.StringVar(&cfg.lang, "lang", "zh-CN", "")
	fs.StringVar(&cfg.ipinfoToken, "ipinfo-token", os.Getenv("IPINFO_TOKEN"), "")
	fs.BoolVar(&showVersion, "v", false, "")
	fs.BoolVar(&showVersion, "version", false, "")
	fs.BoolVar(&showHelp, "h", false, "")
	fs.BoolVar(&showHelp, "help", false, "")
	if err := fs.Parse(reorderArgs(args)); err != nil {
		fmt.Fprintf(stderr, "参数错误: %v\n\n", err)
		printUsage(stderr)
		return 2
	}
	if showHelp {
		printUsage(stdout)
		return 0
	}
	if showVersion {
		fmt.Fprintf(stdout, "goip %s\n", source.Version)
		return 0
	}
	if timeoutSec <= 0 {
		timeoutSec = 8
	}
	cfg.timeout = time.Duration(timeoutSec * float64(time.Second))

	if sub == "sources" {
		printSources(stdout)
		return 0
	}

	sources, err := selectSources(cfg.sourceSpec)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return 2
	}
	eng := &engine{
		sources: sources,
		opt:     source.Options{Lang: cfg.lang, IPInfoToken: cfg.ipinfoToken},
		timeout: cfg.timeout,
		cache:   make(map[string][]source.Result),
	}
	ctx := context.Background()

	// goip myip，或终端交互下无参数时：探测本机公网 IP 并查询
	if sub == "myip" || (len(fs.Args()) == 0 && isTerminal(stdin)) {
		return runMyIP(ctx, cfg, eng, stdout, stderr)
	}

	// 命令行参数模式
	if len(fs.Args()) > 0 {
		jsonOut := []queryJSON{}
		first := true
		for _, arg := range fs.Args() {
			targets, errMsg := parseArg(ctx, arg)
			if errMsg != "" {
				fmt.Fprintf(stderr, "错误: %s\n", errMsg)
				continue
			}
			if len(targets) == 0 {
				// 没有可识别的 IP/域名：原样输出，便于续接管道
				if !cfg.asJSON {
					if !first {
						fmt.Fprintln(stdout)
					}
					fmt.Fprintln(stdout, arg)
					first = false
				}
				continue
			}
			for _, t := range targets {
				results := eng.query(ctx, t.IP)
				if cfg.asJSON {
					jsonOut = append(jsonOut, queryJSON{Query: t.Query, IP: t.IP, Results: results})
					continue
				}
				if !first {
					fmt.Fprintln(stdout)
				}
				renderIPText(stdout, t.Header, results)
				first = false
			}
		}
		if cfg.asJSON {
			writeJSON(stdout, jsonOut)
		}
		return 0
	}

	// 标准输入模式：逐行提取 IP 并查询
	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	jsonOut := []queryJSON{}
	seenJSON := make(map[string]bool)
	first := true
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "quit" || trimmed == "exit" {
			break
		}
		ips := iputil.ExtractIPs(line)
		if len(ips) == 0 {
			if !cfg.asJSON {
				fmt.Fprintln(stdout, line)
			}
			continue
		}
		for _, ip := range ips {
			results := eng.query(ctx, ip)
			if cfg.asJSON {
				if !seenJSON[ip] {
					seenJSON[ip] = true
					jsonOut = append(jsonOut, queryJSON{IP: ip, Results: results})
				}
				continue
			}
			if !first {
				fmt.Fprintln(stdout)
			}
			renderIPText(stdout, ip, results)
			first = false
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(stderr, "读取标准输入失败: %v\n", err)
		return 1
	}
	if cfg.asJSON {
		writeJSON(stdout, jsonOut)
	}
	return 0
}

// valueFlags 是带参数值的选项名（不含前缀横线）。
var valueFlags = map[string]bool{
	"s": true, "source": true,
	"t": true, "timeout": true,
	"lang": true, "ipinfo-token": true,
}

// reorderArgs 把选项统一挪到位置参数之前，使 "goip 8.8.8.8 -s ip.sb" 这类写法可用
// （标准 flag 包遇到第一个非选项参数就会停止解析）。
func reorderArgs(args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

func runMyIP(ctx context.Context, cfg cliConfig, eng *engine, stdout, stderr io.Writer) int {
	refl := source.DetectMyIP(ctx, eng.timeout)
	reflWidth := 0
	for _, r := range refl {
		if len(r.Name) > reflWidth {
			reflWidth = len(r.Name)
		}
	}
	chosen := ""
	for _, r := range refl {
		if r.OK {
			chosen = r.IP
			break
		}
	}
	if chosen == "" {
		if cfg.asJSON {
			writeJSON(stdout, struct {
				Reflectors []source.ReflectorResult `json:"reflectors"`
				Error      string                   `json:"error"`
			}{Reflectors: refl, Error: "无法获取本机公网 IP"})
		} else {
			fmt.Fprintln(stderr, styleErr.Sprint("无法获取本机公网 IP:"))
			for _, r := range refl {
				fmt.Fprintf(stderr, "  %s  %s\n", styleSource.Sprint(padRight(r.Name, reflWidth)), r.Error)
			}
		}
		return 1
	}
	results := eng.query(ctx, chosen)
	if cfg.asJSON {
		writeJSON(stdout, myIPJSON{IP: chosen, Reflectors: refl, Results: results})
		return 0
	}

	distinct := map[string]bool{}
	for _, r := range refl {
		if r.OK {
			distinct[r.IP] = true
		}
	}
	if len(distinct) <= 1 {
		fmt.Fprintf(stdout, "本机公网 IP: %s\n", styleIP.Sprint(chosen))
	} else {
		fmt.Fprintln(stdout, "各探测源返回的公网 IP 不一致（可能存在代理或分流）:")
		for _, r := range refl {
			if r.OK {
				fmt.Fprintf(stdout, "  %s  %s\n", styleSource.Sprint(padRight(r.Name, reflWidth)), r.IP)
			} else {
				fmt.Fprintf(stdout, "  %s  %s\n", styleSource.Sprint(padRight(r.Name, reflWidth)), styleErr.Sprint("✗ "+r.Error))
			}
		}
		fmt.Fprintf(stdout, "使用第一个结果: %s\n", styleIP.Sprint(chosen))
	}
	fmt.Fprintln(stdout)
	renderIPText(stdout, chosen, results)
	return 0
}

func (e *engine) query(ctx context.Context, ip string) []source.Result {
	if r, ok := e.cache[ip]; ok {
		return r
	}
	r := source.QueryAll(ctx, ip, e.sources, e.opt, e.timeout)
	e.cache[ip] = r
	return r
}

func selectSources(spec string) ([]source.Source, error) {
	all := source.All()
	if strings.TrimSpace(spec) == "" {
		out := make([]source.Source, 0, len(all))
		for _, s := range all {
			if s.Default() {
				out = append(out, s)
			}
		}
		return out, nil
	}
	lookup := make(map[string]bool, len(all))
	names := make([]string, 0, len(all))
	for _, s := range all {
		lookup[s.Name()] = true
		names = append(names, s.Name())
	}
	chosen := make(map[string]bool)
	for _, part := range strings.Split(spec, ",") {
		name := strings.ToLower(strings.TrimSpace(part))
		if name == "" {
			continue
		}
		switch name {
		case "all", "default":
			for _, s := range all {
				if name == "all" || s.Default() {
					chosen[s.Name()] = true
				}
			}
			continue
		}
		if canonical, ok := source.Alias(name); ok {
			name = canonical
		}
		if !lookup[name] {
			return nil, fmt.Errorf("未知数据源 %q，可用: %s（或 all）", part, strings.Join(names, ", "))
		}
		chosen[name] = true
	}
	var out []source.Source
	for _, s := range all {
		if chosen[s.Name()] {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("未选择任何数据源")
	}
	return out, nil
}

func parseArg(ctx context.Context, arg string) (targets []target, errMsg string) {
	if ip, ok := iputil.ParseIP(arg); ok {
		return []target{{IP: ip, Header: ip}}, ""
	}
	if ips := iputil.ExtractIPs(arg); len(ips) > 0 {
		for _, ip := range ips {
			targets = append(targets, target{IP: ip, Header: ip})
		}
		return targets, ""
	}
	domain := strings.TrimSuffix(strings.TrimSpace(arg), ".")
	if iputil.LooksLikeDomain(domain) {
		ips, err := iputil.ResolveDomain(ctx, domain)
		if err != nil {
			return nil, fmt.Sprintf("解析域名 %s 失败: %v", domain, err)
		}
		for _, ip := range ips {
			targets = append(targets, target{
				IP:     ip,
				Query:  domain,
				Header: fmt.Sprintf("%s (%s)", domain, ip),
			})
		}
		return targets, ""
	}
	return nil, ""
}

func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func printSources(w io.Writer) {
	t := &table{
		headers:   []string{"数据源", "默认", "说明", "站点"},
		maxWidths: []int{0, 0, 46, 0},
	}
	for _, s := range source.All() {
		def := "-"
		if s.Default() {
			def = "是"
		}
		t.rows = append(t.rows, []tableCell{
			{text: s.Name(), style: styleSource},
			{text: def},
			{text: s.Description()},
			{text: s.Site()},
		})
	}
	t.render(w)
	fmt.Fprintln(w)
	fmt.Fprintf(w, "本机 IP 探测源 (goip myip): %s\n", source.ReflectorNames())
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `goip %s - 在线 IP 归属信息查询工具（实时请求在线数据源，不依赖本地数据库）

用法:
  goip [选项] <IP|域名|文本>...   查询指定 IP；文本中的 IP 会被自动提取，域名会先解析
  goip [选项] < 文件或管道         逐行读取输入并提取 IP 查询（可配合 dig / nslookup / 日志）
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

示例:
  goip 8.8.8.8                          使用默认数据源查询
  goip -s all 1.1.1.1                   使用全部数据源查询
  goip -s cip.cc,ip-api.com 223.5.5.5   只使用指定数据源
  goip -j 8.8.8.8                       输出 JSON
  goip example.com                      先解析域名再查询
  echo "connect 8.8.8.8:443" | goip     从管道文本中提取 IP 查询
  goip myip                             查看本机公网 IP 及其归属
  goip sources                          查看数据源列表
`, source.Version)
}
