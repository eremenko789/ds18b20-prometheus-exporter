package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	listenAddr = flag.String("listen", ":9000", "HTTP listen address")
	w1Path     = flag.String("path", "/sys/bus/w1/devices", "Path to 1-wire devices")
	logLevel   = flag.String("log", "info", "Log level: debug, info, warn, error")
)

func main() {
	flag.Parse()

	// Setup logging
	var handler slog.Handler
	switch *logLevel {
	case "debug":
		handler = slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})
	case "warn":
		handler = slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})
	case "error":
		handler = slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})
	default:
		handler = slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})
	}

	logger := slog.New(handler)
	logger.Info("Log level", "level", *logLevel)
	// Create collector
	collector := NewDS18B20Collector(*w1Path, logger)
	if err := prometheus.Register(collector); err != nil {
		logger.Error("Failed to register collector", "error", err)
		os.Exit(1)
	}

	// Setup HTTP handlers
	http.Handle("/metrics", promhttp.Handler())
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK\n"))
	})

	// Start HTTP server
	logger.Info("Starting DS18B20 Prometheus exporter", "addr", *listenAddr, "path", *w1Path)
	go func() {
		if err := http.ListenAndServe(*listenAddr, nil); err != nil {
			logger.Error("HTTP server error", "error", err)
		}
	}()

	// Wait for interrupt signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	logger.Info("Shutting down gracefully")
	time.Sleep(100 * time.Millisecond)
}
