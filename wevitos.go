// Package wevitos provides error tracking for Go applications.
//
// Usage:
//
//	wevitos.Init(wevitos.Config{APIKey: "YOUR_KEY"})
//	defer wevitos.Recover()
//
//	// or manually:
//	wevitos.Notify(err)
package wevitos

import (
	"fmt"
	"os"
	"runtime"
	"sync"
)

const defaultEndpoint = "https://wevitos.com/api/ingest/events/"

// Config holds the configuration for the Wevitos client.
type Config struct {
	APIKey      string
	Environment string // default: "production"
	Release     string
	ServerName  string
}

// Frame represents a single stack frame.
type Frame struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Function string `json:"function"`
}

var (
	globalConfig Config
	configured   bool
	mu           sync.RWMutex
)

// Init initializes the global Wevitos client.
func Init(cfg Config) {
	mu.Lock()
	defer mu.Unlock()
	if cfg.Environment == "" {
		cfg.Environment = "production"
	}
	if cfg.ServerName == "" {
		cfg.ServerName, _ = os.Hostname()
	}
	globalConfig = cfg
	configured = true
}

// Notify sends an error report to Wevitos.
func Notify(err error, extra ...map[string]interface{}) {
	mu.RLock()
	if !configured {
		mu.RUnlock()
		return
	}
	cfg := globalConfig
	mu.RUnlock()

	frames := captureStack(3) // skip Notify, captureStack
	metadata := map[string]interface{}{}
	if len(extra) > 0 && extra[0] != nil {
		metadata["extra"] = extra[0]
	}

	payload := map[string]interface{}{
		"exception_class": fmt.Sprintf("%T", err),
		"message":         err.Error(),
		"stacktrace":      frames,
		"metadata":        metadata,
		"server_name":     cfg.ServerName,
		"environment":     cfg.Environment,
		"release":         cfg.Release,
	}

	// Fire and forget in a goroutine
	go func() {
		_ = sendPayload(defaultEndpoint, cfg.APIKey, payload)
	}()
}

// Recover captures a panic and reports it to Wevitos. Use with defer.
func Recover() {
	if r := recover(); r != nil {
		var err error
		switch v := r.(type) {
		case error:
			err = v
		default:
			err = fmt.Errorf("%v", v)
		}
		Notify(err)
	}
}

func captureStack(skip int) []Frame {
	var frames []Frame
	pcs := make([]uintptr, 50)
	n := runtime.Callers(skip, pcs)
	pcs = pcs[:n]

	runtimeFrames := runtime.CallersFrames(pcs)
	for {
		f, more := runtimeFrames.Next()
		frames = append(frames, Frame{
			File:     f.File,
			Line:     f.Line,
			Function: f.Function,
		})
		if !more {
			break
		}
	}
	return frames
}
