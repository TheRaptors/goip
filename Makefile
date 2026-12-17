.PHONY: build build-windows build-linux build-linux-arm64 test vet clean

# 同时构建 Windows 与 WSL/Linux 可执行文件
build: build-windows build-linux

# Windows (x86_64)
build-windows:
	go build -o goip.exe .

# WSL / Linux (x86_64)
build-linux:
	GOOS=linux GOARCH=amd64 go build -o goip .

# Linux ARM64（如 ARM 版 WSL / 服务器）
build-linux-arm64:
	GOOS=linux GOARCH=arm64 go build -o goip-linux-arm64 .

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -f goip.exe goip goip-linux-arm64
