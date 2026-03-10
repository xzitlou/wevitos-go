package wevitos

import (
	"fmt"
	"io"
	"net/http"
)

// Middleware wraps an http.Handler and reports panics to Wevitos.
//
// Usage:
//
//	mux := http.NewServeMux()
//	mux.HandleFunc("/", handler)
//	http.ListenAndServe(":8080", wevitos.Middleware(mux))
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				var err error
				switch v := rec.(type) {
				case error:
					err = v
				default:
					err = fmt.Errorf("%v", v)
				}

				mu.RLock()
				cfg := globalConfig
				ok := configured
				mu.RUnlock()

				if ok {
					frames := captureStack(3)
					reqData := map[string]interface{}{
						"method": r.Method,
						"url":    r.URL.String(),
						"host":   r.Host,
					}

					// Capture request body (up to 2KB)
					if r.Body != nil {
						if bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 2048)); err == nil && len(bodyBytes) > 0 {
							reqData["body"] = string(bodyBytes)
						}
					}

					metadata := map[string]interface{}{
						"request": reqData,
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

					// Send synchronously during panic recovery
					_ = sendPayload(defaultEndpoint, cfg.APIKey, payload)
				}

				// Re-panic so the default http server can log it
				panic(rec)
			}
		}()

		next.ServeHTTP(w, r)
	})
}
