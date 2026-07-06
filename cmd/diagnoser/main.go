package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
	"github.com/kube-ai-diagnoser/diagnoser/internal/pipeline"
	"github.com/kube-ai-diagnoser/diagnoser/internal/watcher"
	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

func main() {
	configPath := flag.String("config", "", "path to config YAML file")
	kubeconfig := flag.String("kubeconfig", "", "path to kubeconfig (empty for in-cluster)")
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config failed", "error", err)
		os.Exit(1)
	}

	restCfg, err := buildKubeConfig(*kubeconfig)
	if err != nil {
		slog.Error("build kubeconfig failed", "error", err)
		os.Exit(1)
	}

	clientset, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		slog.Error("create kubernetes client failed", "error", err)
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	eventCh := make(chan models.AlertEvent, cfg.Pipeline.EventBufferSize)

	pipe, err := pipeline.New(*cfg, clientset, eventCh)
	if err != nil {
		slog.Error("create pipeline failed", "error", err)
		os.Exit(1)
	}

	pipe.Run(ctx)

	w := watcher.New(clientset, cfg.Watcher, eventCh)
	go func() {
		if err := w.Run(ctx); err != nil && ctx.Err() == nil {
			slog.Error("event watcher stopped", "error", err)
			cancel()
		}
	}()

	pw := watcher.NewPodWatcher(clientset, cfg.Watcher, eventCh)
	go func() {
		if err := pw.Run(ctx); err != nil && ctx.Err() == nil {
			slog.Error("pod watcher stopped", "error", err)
			cancel()
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("/metrics", promhttp.Handler())

	server := &http.Server{Addr: cfg.Server.Addr, Handler: mux}
	go func() {
		slog.Info("http server listening", "addr", cfg.Server.Addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server failed", "error", err)
			cancel()
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.AI.Timeout)
	defer shutdownCancel()
	_ = server.Shutdown(shutdownCtx)

	close(eventCh)
	pipe.Wait()
}

func buildKubeConfig(explicitPath string) (*rest.Config, error) {
	if explicitPath != "" {
		return clientcmd.BuildConfigFromFlags("", explicitPath)
	}
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules,
		&clientcmd.ConfigOverrides{},
	).ClientConfig()
}
