package main

import (
	"bufio"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
)

type DS18B20Collector struct {
	w1Path       string
	logger       *slog.Logger
	mu           sync.Mutex
	lastTemps    map[string]float64
	lastErrors   map[string]int64
	titles       map[string]string
	totalScrapes int64
	scrapeErrors int64
}

func NewDS18B20Collector(w1Path string, logger *slog.Logger, titles map[string]string) *DS18B20Collector {
	return &DS18B20Collector{
		w1Path:     w1Path,
		logger:     logger,
		lastTemps:  make(map[string]float64),
		lastErrors: make(map[string]int64),
		titles:     titles,
	}
}

func (c *DS18B20Collector) Describe(ch chan<- *prometheus.Desc) {
	ch <- prometheus.NewDesc("ds18b20_temperature_celsius",
		"DS18B20 temperature in Celsius",
		[]string{"sensor_id", "title"}, nil)
	ch <- prometheus.NewDesc("ds18b20_read_errors_total",
		"Total read errors for sensor",
		[]string{"sensor_id", "title"}, nil)
	ch <- prometheus.NewDesc("ds18b20_scrapes_total",
		"Total scrapes", nil, nil)
	ch <- prometheus.NewDesc("ds18b20_scrape_errors_total",
		"Total scrape errors", nil, nil)
}

func (c *DS18B20Collector) Collect(ch chan<- prometheus.Metric) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.totalScrapes++

	// Read all 1-wire devices
	dirs, err := os.ReadDir(c.w1Path)
	if err != nil {
		c.logger.Error("Failed to read 1-wire path", "error", err)
		c.scrapeErrors++
		return
	}

	for _, dir := range dirs {
		fullPath := filepath.Join(c.w1Path, dir.Name())
		c.logger.Debug("Reading sensor", "dir_name", dir.Name(), "full_path", fullPath)
		
		// Check if it's a directory (including symlinks to directories)
		info, err := os.Stat(fullPath)
		if err != nil {
			c.logger.Debug("Failed to stat path", "path", fullPath, "error", err)
			continue
		}
		if !info.IsDir() {
			c.logger.Debug("Not a directory", "sensor_id", dir.Name())
			continue
		}
		
		if !strings.HasPrefix(dir.Name(), "28-") {
			c.logger.Debug("Not a DS18B20 sensor", "sensor_id", dir.Name())
			continue
		}

		sensorID := dir.Name()
		c.logger.Debug("Reading sensor", "sensor_id", sensorID)
		temp, err := c.readTemperature(sensorID)
		title := ""
		if c.titles != nil {
			title = c.titles[sensorID]
		}
		if err != nil {
			c.logger.Warn("Failed to read sensor", "sensor_id", sensorID, "error", err)
			c.lastErrors[sensorID]++
		} else {
			c.logger.Debug("Read sensor", "sensor_id", sensorID, "temp", temp)
			c.lastTemps[sensorID] = temp
		}

		// Emit temperature metric
		ch <- prometheus.MustNewConstMetric(
			prometheus.NewDesc("ds18b20_temperature_celsius",
				"DS18B20 temperature in Celsius",
				[]string{"sensor_id", "title"}, nil),
			prometheus.GaugeValue,
			temp,
			sensorID, title,
		)

		// Emit error counter
		ch <- prometheus.MustNewConstMetric(
			prometheus.NewDesc("ds18b20_read_errors_total",
				"Total read errors for sensor",
				[]string{"sensor_id", "title"}, nil),
			prometheus.CounterValue,
			float64(c.lastErrors[sensorID]),
			sensorID, title,
		)
	}

	// Emit scrape counters
	ch <- prometheus.MustNewConstMetric(
		prometheus.NewDesc("ds18b20_scrapes_total", "Total scrapes", nil, nil),
		prometheus.CounterValue,
		float64(c.totalScrapes),
	)

	ch <- prometheus.MustNewConstMetric(
		prometheus.NewDesc("ds18b20_scrape_errors_total", "Total scrape errors", nil, nil),
		prometheus.CounterValue,
		float64(c.scrapeErrors),
	)
}

func (c *DS18B20Collector) readTemperature(sensorID string) (float64, error) {
	w1SlavePath := filepath.Join(c.w1Path, sensorID, "w1_slave")

	file, err := os.Open(w1SlavePath)
	if err != nil {
		return 0, fmt.Errorf("cannot open %s: %w", w1SlavePath, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var line string
	for scanner.Scan() {
		line = scanner.Text()
	}

	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("read error: %w", err)
	}

	// Parse temperature from "t=25500" format (millidegrees)
	parts := strings.Fields(line)
	for _, part := range parts {
		if strings.HasPrefix(part, "t=") {
			tempStr := strings.TrimPrefix(part, "t=")
			tempInt, err := strconv.ParseInt(tempStr, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("cannot parse temperature: %w", err)
			}
			return float64(tempInt) / 1000.0, nil
		}
	}

	return 0, fmt.Errorf("temperature not found in output")
}
