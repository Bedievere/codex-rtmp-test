package main

import (
	"os"
	"strconv"
)

type Config struct {
	ApiAddr        string
	SrsRtmpBase    string
	SrsWhepBase    string
	SrsApp         string
	FfmpegBin      string
	FfprobeBin     string
	FifoDir        string
	RunDir         string
	ZmqBasePort    int
	ProbeInterval  int
	FailThreshold  int
	SuccessThreshold int
	FallbackText   string
	FallbackFont   string
}

func LoadConfig() Config {
	cfg := Config{
		ApiAddr:         getEnv("API_ADDR", ":8090"),
		SrsRtmpBase:     getEnv("SRS_RTMP_URL", "rtmp://localhost/live"),
		SrsWhepBase:     getEnv("SRS_WHEP_BASE", "http://localhost:1985/rtc/v1/whep/"),
		SrsApp:          getEnv("SRS_APP", "live"),
		FfmpegBin:       getEnv("FFMPEG_BIN", "ffmpeg"),
		FfprobeBin:      getEnv("FFPROBE_BIN", "ffprobe"),
		FifoDir:         getEnv("FIFO_DIR", "/tmp/switchdemo/fifo"),
		RunDir:          getEnv("RUN_DIR", "/tmp/switchdemo/run"),
		ZmqBasePort:     getEnvInt("ZMQ_BASE_PORT", 5600),
		ProbeInterval:   getEnvInt("PROBE_INTERVAL", 2),
		FailThreshold:   getEnvInt("PROBE_FAILS", 3),
		SuccessThreshold: getEnvInt("PROBE_SUCCESSES", 3),
		FallbackText:    getEnv("FALLBACK_TEXT", ""),
		FallbackFont:    getEnv("FALLBACK_FONT", ""),
	}
	return cfg
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return def
}
