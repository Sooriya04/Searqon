package utils

import (
	"compress/gzip"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

type clientLimiterEntry struct {
	limiter  *rate.Limiter
	lastSeen atomic.Int64 // unix seconds
}

var (
	clientLimiters     sync.Map
	clientLimiterCount atomic.Int64
	clientCleanupOnce  sync.Once
)

const maxClientLimiters = 4096

func evictClientLimiters(olderThan time.Duration, targetMax int64) {
	threshold := time.Now().Add(-olderThan).Unix()
	clientLimiters.Range(func(key, val interface{}) bool {
		if entry, ok := val.(*clientLimiterEntry); ok {
			if entry.lastSeen.Load() < threshold {
				if _, deleted := clientLimiters.LoadAndDelete(key); deleted {
					clientLimiterCount.Add(-1)
				}
			}
		}
		return true
	})
	if targetMax > 0 && clientLimiterCount.Load() >= targetMax {
		clientLimiters.Range(func(key, _ interface{}) bool {
			if clientLimiterCount.Load() < targetMax {
				return false
			}
			if _, deleted := clientLimiters.LoadAndDelete(key); deleted {
				clientLimiterCount.Add(-1)
			}
			return true
		})
	}
}

func startClientLimiterCleanup() {
	clientCleanupOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(10 * time.Minute)
			for range ticker.C {
				evictClientLimiters(15*time.Minute, 0)
			}
		}()
	})
}

func getClientLimiter(ip string) *rate.Limiter {
	startClientLimiterCleanup()
	nowUnix := time.Now().Unix()
	if val, found := clientLimiters.Load(ip); found {
		entry := val.(*clientLimiterEntry)
		entry.lastSeen.Store(nowUnix)
		return entry.limiter
	}
	if clientLimiterCount.Load() >= maxClientLimiters {
		evictClientLimiters(5*time.Minute, maxClientLimiters)
	}
	entry := &clientLimiterEntry{
		limiter: rate.NewLimiter(rate.Limit(2.0), 30), // 2 req/sec average, burst 30
	}
	entry.lastSeen.Store(nowUnix)
	actual, loaded := clientLimiters.LoadOrStore(ip, entry)
	if !loaded {
		clientLimiterCount.Add(1)
	}
	actEntry := actual.(*clientLimiterEntry)
	actEntry.lastSeen.Store(nowUnix)
	return actEntry.limiter
}

// GetClientIP extracts the real client IP address.
// If the direct remote client IP is a trusted proxy (e.g. loopback, private network, or configured TRUSTED_PROXIES),
// it inspects X-Forwarded-For or X-Real-IP.
// If the direct remote IP is untrusted (e.g. direct public internet client), proxy headers are ignored to prevent rate limit bypass spoofing.
func GetClientIP(r *http.Request) string {
	remoteIP := extractRemoteIP(r.RemoteAddr)

	if remoteIP != "" && isTrustedProxy(remoteIP) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				ip := strings.TrimSpace(parts[i])
				if parsed := net.ParseIP(ip); parsed != nil && !isTrustedProxy(ip) {
					return ip
				}
			}
		}

		if xrip := strings.TrimSpace(r.Header.Get("X-Real-IP")); xrip != "" {
			if parsed := net.ParseIP(xrip); parsed != nil {
				return xrip
			}
		}
	}

	if remoteIP != "" {
		return remoteIP
	}

	return "127.0.0.1"
}

func extractRemoteIP(rawRemote string) string {
	rawRemote = strings.TrimSpace(rawRemote)
	if ip, _, err := net.SplitHostPort(rawRemote); err == nil {
		if parsed := net.ParseIP(ip); parsed != nil {
			return ip
		}
	} else {
		// Clean possible bracketed IPv6 or plain IP without port
		cleanRemote := strings.Trim(rawRemote, "[]")
		if parsed := net.ParseIP(cleanRemote); parsed != nil {
			return cleanRemote
		}
	}
	return ""
}

// IsTrustedProxyRequest returns true if the request's direct remote IP is a trusted reverse proxy.
func IsTrustedProxyRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	remoteIP := extractRemoteIP(r.RemoteAddr)
	return remoteIP != "" && isTrustedProxy(remoteIP)
}

func isTrustedProxy(ipStr string) bool {
	parsed := net.ParseIP(ipStr)
	if parsed == nil {
		return false
	}

	// 1. Check explicit TRUSTED_PROXIES env var if configured
	if env := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES")); env != "" {
		if env == "*" {
			return true
		}
		for _, item := range strings.Split(env, ",") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			if _, cidr, err := net.ParseCIDR(item); err == nil {
				if cidr.Contains(parsed) {
					return true
				}
			} else if targetIP := net.ParseIP(item); targetIP != nil {
				if targetIP.Equal(parsed) {
					return true
				}
			}
		}
		return false
	}

	// 2. Check if proxy trusting is explicitly disabled
	if trustEnv := strings.ToLower(strings.TrimSpace(os.Getenv("TRUST_PROXY_HEADERS"))); trustEnv == "false" || trustEnv == "0" {
		return false
	}

	// 3. By default, trust loopback and private network proxies (Docker, Nginx, K8s internal IPs)
	return parsed.IsLoopback() || parsed.IsPrivate()
}

// InboundRateLimitMiddleware protects Searqon from client API rate limit abuse.
func InboundRateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := GetClientIP(r)

		limiter := getClientLimiter(ip)
		if !limiter.Allow() {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"too many requests, rate limit exceeded"}`))
			return
		}

		next.ServeHTTP(w, r)
	})
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz          *gzip.Writer
	status      int
	wroteHeader bool
	headerSent  bool
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	if g.wroteHeader {
		return
	}
	g.status = code
	g.wroteHeader = true
	if !canCompressStatus(code) {
		g.ResponseWriter.WriteHeader(code)
		g.headerSent = true
	}
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	if !g.wroteHeader {
		g.status = http.StatusOK
		g.wroteHeader = true
	}
	if !canCompressStatus(g.status) {
		if !g.headerSent {
			g.ResponseWriter.WriteHeader(g.status)
			g.headerSent = true
		}
		return g.ResponseWriter.Write(b)
	}

	if g.gz == nil {
		if g.ResponseWriter.Header().Get("Content-Encoding") != "" {
			if !g.headerSent {
				g.ResponseWriter.WriteHeader(g.status)
				g.headerSent = true
			}
			return g.ResponseWriter.Write(b)
		}
		g.ResponseWriter.Header().Del("Content-Length")
		g.ResponseWriter.Header().Set("Content-Encoding", "gzip")
		if !g.headerSent {
			g.ResponseWriter.WriteHeader(g.status)
			g.headerSent = true
		}
		g.gz = gzip.NewWriter(g.ResponseWriter)
	}
	return g.gz.Write(b)
}

func (g *gzipResponseWriter) Flush() {
	if g.gz != nil {
		_ = g.gz.Flush()
	} else if !g.headerSent && g.wroteHeader {
		g.ResponseWriter.WriteHeader(g.status)
		g.headerSent = true
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func canCompressStatus(status int) bool {
	if status == http.StatusNoContent || status == http.StatusNotModified || (status >= 100 && status < 200) {
		return false
	}
	return true
}

// GzipCompressionMiddleware automatically compresses HTTP responses when client sends Accept-Encoding: gzip.
func GzipCompressionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
			strings.Contains(r.Header.Get("Accept"), "text/event-stream") ||
			strings.HasPrefix(r.URL.Path, "/search/stream") ||
			strings.HasPrefix(r.URL.Path, "/mcp") {
			next.ServeHTTP(w, r)
			return
		}

		gzw := &gzipResponseWriter{ResponseWriter: w}
		defer func() {
			if gzw.gz != nil {
				_ = gzw.gz.Close()
			} else if !gzw.headerSent && gzw.wroteHeader {
				gzw.ResponseWriter.WriteHeader(gzw.status)
				gzw.headerSent = true
			}
		}()

		next.ServeHTTP(gzw, r)
	})
}

// responseWriter is a minimal wrapper to capture the HTTP status code.
type responseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (rw *responseWriter) WriteHeader(code int) {
	if rw.wroteHeader {
		return
	}
	rw.status = code
	rw.ResponseWriter.WriteHeader(code)
	rw.wroteHeader = true
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	if !rw.wroteHeader {
		rw.WriteHeader(http.StatusOK)
	}
	return rw.ResponseWriter.Write(b)
}

func (rw *responseWriter) Flush() {
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (rw *responseWriter) Unwrap() http.ResponseWriter {
	return rw.ResponseWriter
}

// HTTPLogger is a middleware that logs all incoming HTTP requests using slog.
func HTTPLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		RecordEndpointCall(r.URL.Path)
		if onTotalRequestsHook != nil {
			onTotalRequestsHook()
		}

		start := time.Now()

		rw := &responseWriter{
			ResponseWriter: w,
			status:         http.StatusOK, // Default to 200 OK
		}

		next.ServeHTTP(rw, r)

		duration := time.Since(start)

		slog.Info("HTTP Request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rw.status,
			"duration_ms", duration.Milliseconds(),
			"client_ip", r.RemoteAddr,
			"user_agent", r.UserAgent(),
		)
	})
}

// MaxBodySizeMiddleware caps incoming request bodies to maxBytes using http.MaxBytesReader.
func MaxBodySizeMiddleware(maxBytes int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
		}
		next.ServeHTTP(w, r)
	})
}
