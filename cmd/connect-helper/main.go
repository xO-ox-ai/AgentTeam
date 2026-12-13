package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"agentteam/internal/connect"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	server := flag.String("server", "", "Docker server address / Docker 服务器地址")
	cert := flag.String("cert", filepath.Join(filepath.Dir(exe), "connect-root.pem"), "Deployment's public helper certificate / 部署的助手公钥证书")
	port := flag.Int("port", 18281, "Local port (1024–65535) / 本机端口")
	headless := flag.Bool("no-browser", false, "Print the local address without opening a browser / 仅打印本机地址")
	flag.Parse()
	if *port < 1024 || *port > 65535 {
		return fmt.Errorf("invalid local port / 本机端口无效")
	}
	if *server == "" {
		fmt.Print("Docker server address / 输入 Docker 服务器地址 (http://IP:port): ")
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			return err
		}
		*server = strings.TrimSpace(line)
	}
	public, err := os.ReadFile(*cert)
	if err != nil {
		return fmt.Errorf("copy connect-root.pem beside the helper / 请将部署导出的 connect-root.pem 放在助手旁边: %w", err)
	}
	cfg, err := connect.Trust(public)
	if err != nil {
		return err
	}
	dial := func() (net.Conn, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return connect.Dial(ctx, *server, cfg)
	}
	probe, err := dial()
	if err != nil {
		return fmt.Errorf("check server address and deployment certificate / 请检查服务地址与部署证书: %w", err)
	}
	probe.Close()
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	defer listener.Close()
	fmt.Printf("Open http://%s on this computer, sign in and choose Add device. Keep this window open.\n请在这台电脑打开 http://%s，登录后选择「接入新终端」，并保持助手运行。\n", listener.Addr(), listener.Addr())
	if !*headless {
		address := "http://" + listener.Addr().String()
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "windows":
			cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address)
		case "darwin":
			cmd = exec.Command("/usr/bin/open", address)
		case "linux":
			cmd = exec.Command("xdg-open", address)
		}
		if cmd != nil && cmd.Start() == nil {
			go cmd.Wait()
		}
	}

	for {
		local, err := listener.Accept()
		if err != nil {
			return err
		}
		go func() {
			remote, err := dial()
			if err != nil {
				local.Close()
				fmt.Fprintln(os.Stderr, "Server unavailable / 服务器连接失败")
				return
			}
			connect.Forward(local, remote)
		}()
	}
}
