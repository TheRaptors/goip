package main

import (
	"os"

	"github.com/fatih/color"

	"goip/cmd"
)

func main() {
	// color.Output 在 Windows 下会经由 go-colorable 适配旧版控制台的 ANSI 序列
	os.Exit(cmd.Execute(os.Args[1:], os.Stdin, color.Output, os.Stderr))
}
