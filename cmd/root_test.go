package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/fatih/color"

	"goip/internal/source"
)

func TestSelectSources(t *testing.T) {
	def, err := selectSources("")
	if err != nil {
		t.Fatal(err)
	}
	if len(def) != 5 {
		t.Errorf("default sources = %d, want 5", len(def))
	}
	for _, s := range def {
		if !s.Default() {
			t.Errorf("%s should not be in default set", s.Name())
		}
	}
	hasZXINC, hasCIP := false, false
	for _, s := range def {
		switch s.Name() {
		case "zxinc":
			hasZXINC = true
		case "cip.cc":
			hasCIP = true
		}
	}
	if !hasZXINC {
		t.Error("zxinc should be in default set")
	}
	if hasCIP {
		t.Error("cip.cc should not be in default set")
	}

	all, err := selectSources("all")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(source.All()) {
		t.Errorf("all sources = %d, want %d", len(all), len(source.All()))
	}

	// 别名、乱序输入最终仍按固定顺序输出
	got, err := selectSources("ipapi, IPSB ,cip")
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := []string{"ip.sb", "ip-api.com", "cip.cc"}
	if len(got) != len(wantOrder) {
		t.Fatalf("got %d sources, want %d", len(got), len(wantOrder))
	}
	for i, name := range wantOrder {
		if got[i].Name() != name {
			t.Errorf("source[%d] = %s, want %s", i, got[i].Name(), name)
		}
	}

	if _, err := selectSources("nope"); err == nil {
		t.Error("expected error for unknown source")
	}
}

func TestRunSourcesAndVersion(t *testing.T) {
	color.NoColor = true
	var out, errBuf bytes.Buffer
	if code := run([]string{"sources"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, errBuf.String())
	}
	for _, name := range []string{"ip.sb", "ipinfo.io", "zxinc", "ip-api.com", "ipwho.is", "cip.cc", "db-ip", "rdap", "ifconfig.me"} {
		if !strings.Contains(out.String(), name) {
			t.Errorf("sources output missing %q", name)
		}
	}

	out.Reset()
	if code := run([]string{"-v"}, strings.NewReader(""), &out, &errBuf); code != 0 || !strings.Contains(out.String(), source.Version) {
		t.Errorf("version output = %q, code = %d", out.String(), code)
	}

	out.Reset()
	if code := run([]string{"-s", "nope", "1.1.1.1"}, strings.NewReader(""), &out, &errBuf); code != 2 {
		t.Errorf("bad source exit code = %d, want 2", code)
	}
}

// 不含 IP 的输入不应触发网络请求，直接原样输出（便于在管道中续接）。
func TestRunPassthroughWithoutNetwork(t *testing.T) {
	color.NoColor = true
	var out, errBuf bytes.Buffer
	in := "hello world\nsecond line\n"
	if code := run([]string{"-s", "ip.sb", "-t", "1"}, strings.NewReader(in), &out, &errBuf); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, errBuf.String())
	}
	if out.String() != in {
		t.Errorf("passthrough output = %q, want %q", out.String(), in)
	}
}

func TestRunArgPassthrough(t *testing.T) {
	color.NoColor = true
	var out, errBuf bytes.Buffer
	if code := run([]string{"not-an-ip"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "not-an-ip" {
		t.Errorf("output = %q", out.String())
	}
}

func TestReorderArgs(t *testing.T) {
	got := reorderArgs([]string{"8.8.8.8", "-s", "ip.sb,cip.cc", "-j", "-t", "5", "1.1.1.1", "--", "-not-flag"})
	want := []string{"-s", "ip.sb,cip.cc", "-j", "-t", "5", "8.8.8.8", "1.1.1.1", "-not-flag"}
	if len(got) != len(want) {
		t.Fatalf("reorderArgs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("reorderArgs = %v, want %v", got, want)
		}
	}
}

// 选项出现在位置参数之后也应生效。
func TestRunFlagsAfterArgs(t *testing.T) {
	color.NoColor = true
	var out, errBuf bytes.Buffer
	if code := run([]string{"hello", "-s", "nope"}, strings.NewReader(""), &out, &errBuf); code != 2 {
		t.Errorf("exit code = %d, want 2 (flag after positional arg not parsed)", code)
	}
}
