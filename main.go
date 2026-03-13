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
	"strings"
)

var (
	listenAddr = flag.String("listen", ":9000", "HTTP listen address")
	w1Path     = flag.String("path", "/sys/bus/w1/devices", "Path to 1-wire devices")
	logLevel   = flag.String("log", "info", "Log level: debug, info, warn, error")
)

type titlesFlag []string

func (t *titlesFlag) String() string {
	return strings.Join(*t, ",")
}

func (t *titlesFlag) Set(value string) error {
	*t = append(*t, value)
	return nil
}

var sensorTitles titlesFlag

func init() {
	flag.Var(&sensorTitles, "title", "Sensor title in the form 'sensor_id:Title text'. Can be specified multiple times.")
}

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

	// Parse sensor titles
	titlesMap := make(map[string]string)
	for _, raw := range sensorTitles {
		parts := strings.SplitN(raw, ":", 2)
		if len(parts) != 2 {
			logger.Warn("Invalid --title format, expected sensor_id:Title text", "value", raw)
			continue
		}
		sensorID := parts[0]
		title := parts[1]
		titlesMap[sensorID] = title
	}

	// Create collector
	collector := NewDS18B20Collector(*w1Path, logger, titlesMap)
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
