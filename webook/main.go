package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/internal/web"
	"github.com/webook-project/webook/webook/ioc"
	"go.uber.org/zap"
)

func main() {
	initViper()
	initLogger()
	closeOTEL := ioc.InitOTEL()
	metricsSrv := initPrometheus()

	app := InitWebServer()
	for _, c := range app.consumers {
		if err := c.Start(); err != nil {
			panic(err)
		}
	}
	app.cron.Start()

	app.web.GET("/hello", func(ctx *gin.Context) {
		ctx.String(http.StatusOK, "hello world")
	})

	httpAddr := strings.TrimSpace(viper.GetString("web.addr"))
	if httpAddr == "" {
		httpAddr = ":8080"
	}
	httpSrv := &http.Server{
		Addr:              httpAddr,
		Handler:           app.web,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		zap.L().Info("webook HTTP gateway listening", zap.String("addr", httpAddr))
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			zap.L().Fatal("HTTP server exited unexpectedly", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	zap.L().Info("shutting down webook gateway...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_ = httpSrv.Shutdown(shutdownCtx)
	if metricsSrv != nil {
		_ = metricsSrv.Shutdown(shutdownCtx)
	}
	closeOTEL(shutdownCtx)

	cronCtx := app.cron.Stop()
	select {
	case <-cronCtx.Done():
	case <-time.After(30 * time.Second):
	}
}

func initLogger() {
	var (
		logger *zap.Logger
		err    error
	)
	if strings.EqualFold(strings.TrimSpace(viper.GetString("app.env")), "prod") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("WEBOOK_ENV")), "prod") {
		logger, err = zap.NewProduction()
	} else {
		logger, err = zap.NewDevelopment()
	}
	if err != nil {
		panic(err)
	}
	zap.ReplaceGlobals(logger)
}

func initViper() {
	cfile := pflag.String("config", "config/dev.yaml", "配置文件路径")
	pflag.Parse()
	viper.SetConfigFile(*cfile)
	if err := viper.ReadInConfig(); err != nil {
		panic(err)
	}
	web.ReloadModerationConfig()
	viper.WatchConfig()
	viper.OnConfigChange(func(e fsnotify.Event) {
		web.ReloadModerationConfig()
		zap.L().Info("config file changed", zap.String("file", e.Name), zap.String("op", e.Op.String()))
	})
}

func initPrometheus() *http.Server {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	srv := &http.Server{
		Addr:              ":8081",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			zap.L().Error("prometheus metrics server failed", zap.Error(err))
		}
	}()
	return srv
}
