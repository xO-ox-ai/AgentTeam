package main

import (
	"agentteam/internal/control"
	"agentteam/web"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:8080", "HTTP listener / HTTP 监听地址")
	origin := flag.String("origin", "http://127.0.0.1:8080", "public HTTP or HTTPS origin / 用户访问服务的 HTTP 或 HTTPS 地址")
	executorOrigin := flag.String("executor-origin", os.Getenv("AGENTTEAM_EXECUTOR_ORIGIN"), "Codex registration and relay origin, defaults to -origin / Codex 注册与中继地址，默认使用 -origin")
	data := flag.String("data", "data", "private persistent state directory / 私有数据目录")
	configPath := flag.String("config", os.Getenv("AGENTTEAM_CONFIG"), "Storage configuration JSON / 存储配置文件")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "AgentTeam usage / 命令用法:")
		flag.PrintDefaults()
	}
	flag.Parse()
	var settings struct {
		Database control.DatabaseConfig `json:"database"`
		Redis    control.RedisConfig    `json:"redis"`
	}
	settings.Redis.Address = os.Getenv("AGENTTEAM_REDIS_ADDRESS")
	if *configPath != "" {
		file, err := os.Open(*configPath)
		if err != nil {
			log.Fatal(err)
		}
		dec := json.NewDecoder(file)
		dec.DisallowUnknownFields()
		if dec.Decode(&settings) != nil || dec.Decode(new(any)) != io.EOF {
			log.Fatal("Invalid storage configuration / 存储配置无效")
		}
		file.Close()
	}
	if dsn := os.Getenv("AGENTTEAM_DATABASE_DSN"); dsn != "" {
		settings.Database.DSN = dsn
	}
	var pairingCA string
	if file := os.Getenv("AGENTTEAM_PAIRING_CA"); file != "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			log.Fatal(err)
		}
		block, _ := pem.Decode(raw)
		if block == nil || block.Type != "CERTIFICATE" {
			log.Fatal("Invalid CA certificate / CA 证书无效")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil || !cert.IsCA {
			log.Fatal("Invalid CA certificate / CA 证书无效")
		}
		pairingCA = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
	}
	app, err := control.New(control.Config{PublicURL: *origin, ExecutorURL: *executorOrigin, PairingCA: pairingCA, DataDir: *data, Web: web.Handler(), Database: settings.Database, Redis: settings.Redis})
	if err != nil {
		log.Fatal("Startup failed / 启动失败: ", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{Addr: *addr, Handler: app, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 32768}
	go app.Run(ctx)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("AgentTeam %s listening / 监听地址 %s", control.Version, *origin)
	err = server.ListenAndServe()
	stop()
	if closeErr := app.Close(); closeErr != nil {
		log.Print("Shutdown failed / 关闭失败: ", closeErr)
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal("Server failed / 服务运行失败: ", err)
	}
}
