// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

//go:build !desktop

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"whale/library/internal/appconfig"
	"whale/library/internal/catalog"
)

func listenLoopback(address string) (net.Listener, error) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	tcp, ok := listener.Addr().(*net.TCPAddr)
	if !ok || !tcp.IP.IsLoopback() {
		listener.Close()
		return nil, errors.New("网页服务只允许绑定回环地址，请使用 127.0.0.1 或 [::1]")
	}
	return listener, nil
}

func limitConcurrency(next http.Handler, maximum int) http.Handler {
	semaphore := make(chan struct{}, maximum)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case semaphore <- struct{}{}:
			defer func() { <-semaphore }()
			next.ServeHTTP(w, r)
		case <-r.Context().Done():
			http.Error(w, "请求已取消", http.StatusRequestTimeout)
		}
	})
}

func loadCatalogConfig(library, metadata, manifest, base, delta, taxonomy, index string) (catalog.Config, error) {
	cfg, err := appconfig.Load()
	if err != nil {
		return catalog.Config{}, err
	}
	if library != "" {
		cfg.LibraryDir = library
	}
	if metadata != "" {
		cfg.MetadataDir = metadata
	}
	if manifest != "" {
		cfg.Manifest = manifest
	}
	if base != "" {
		cfg.BaseTSV = base
	}
	if delta != "" {
		cfg.DeltaTSV = delta
	}
	if taxonomy != "" {
		cfg.TaxonomyPath = taxonomy
	}
	resolved, err := cfg.CatalogConfig()
	if err != nil {
		if errors.Is(err, appconfig.ErrLibraryRequired) {
			return catalog.Config{}, errors.New("首次使用请添加 -library /你的/馆藏根目录（其中含“管理”和“藏书”），或先运行原生窗口选择馆藏目录")
		}
		return catalog.Config{}, err
	}
	if index != "" {
		resolved.IndexPath = index
	}
	return resolved, nil
}

func run(args []string) error {
	flags := flag.NewFlagSet("whale-library-web", flag.ContinueOnError)
	listen := flags.String("listen", "127.0.0.1:0", "回环 HTTP 监听地址")
	library := flags.String("library", "", "馆藏根目录")
	metadata := flags.String("metadata", "", "元数据目录（默认读取用户配置）")
	manifest := flags.String("manifest", "", "馆藏清单路径")
	base := flags.String("base", "", "基础编目 TSV 文件名")
	delta := flags.String("delta", "", "增量编目 TSV 文件名")
	taxonomy := flags.String("taxonomy", "", "多语言分类 JSON 路径（默认读取用户配置）")
	index := flags.String("index", "", "覆盖索引缓存路径（通常无需设置）")
	showVersion := flags.Bool("version", false, "显示版本")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		fmt.Printf("whale-library-web %s (%s)\n", version, runtime.Version())
		return nil
	}
	cfg, err := loadCatalogConfig(invocationPath(*library), invocationPath(*metadata), invocationPath(*manifest), invocationPath(*base), invocationPath(*delta), invocationPath(*taxonomy), invocationPath(*index))
	if err != nil {
		return err
	}
	listener, err := listenLoopback(*listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	cat := catalog.New(cfg)
	if err := cat.Refresh(context.Background()); err != nil {
		return fmt.Errorf("建立馆藏索引：%w", err)
	}
	defer cat.Close()
	assets, err := fs.Sub(webFiles, "web")
	if err != nil {
		return err
	}
	address := listener.Addr().String()
	server := &http.Server{
		Handler:           limitConcurrency(newHandler(cat, address, assets), 8),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 * 1024,
	}
	stopped := make(chan os.Signal, 1)
	signal.Notify(stopped, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stopped)
	shutdownDone := make(chan error, 1)
	go func() {
		<-stopped
		// A second SIGINT/SIGTERM keeps the user's unconditional kill switch.
		signal.Stop(stopped)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		shutdownDone <- server.Shutdown(ctx)
	}()
	log.Printf("馆藏书架网页入口：http://%s", address)
	serveErr := server.Serve(listener)
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	if errors.Is(serveErr, http.ErrServerClosed) {
		if err := <-shutdownDone; err != nil {
			return fmt.Errorf("等待在途请求结束：%w", err)
		}
	}
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
