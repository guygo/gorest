package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

type SimpleLogger struct {
	mu    sync.Mutex
	out   io.Writer
	level Level
}

// ANSI color codes with bold
const (
	colorBlueBold   = "\033[1;38;5;27m"  // Bold Blue
	colorYellowBold = "\033[1;33m"       // Bold Yellow
	colorRedBold    = "\033[1;31m"       // Bold Red
	colorOrangeBold = "\033[1;38;5;208m" // Bold Orange
	colorReset      = "\033[0m"
)

var Logger *SimpleLogger

func InitLogger() {
	lvl := LevelInfo
	if strings.ToLower(os.Getenv("LOG_LEVEL")) == "debug" {
		lvl = LevelDebug
	}
	Logger = &SimpleLogger{
		out:   os.Stdout,
		level: lvl,
	}
}

func SyncLogger() { /* no-op for stdlib logger */ }

func (l *SimpleLogger) log(level Level, msg string, kv ...any) {
	if l == nil || level < l.level {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	// Pick color for level
	var color string
	switch level {
	case LevelInfo:
		color = colorBlueBold
	case LevelWarn:
		color = colorYellowBold
	case LevelError:
		color = colorRedBold
	case LevelDebug:
		color = colorOrangeBold

	default:
		color = ""
	}

	ts := time.Now().Format("2006-01-02 15:04:05")
	lvl := map[Level]string{
		LevelDebug: "DEBUG",
		LevelInfo:  "INFO",
		LevelWarn:  "WARN",
		LevelError: "ERROR",
	}[level]

	file, line := caller()
	// Build log line
	b := &strings.Builder{}
	fmt.Fprintf(b, "%s[%s]%s[%s]: %s file=%s:%d",
		color, lvl, colorReset, ts, escape(msg), file, line,
	)

	for i := 0; i+1 < len(kv); i += 2 {
		k := fmt.Sprint(kv[i])
		v := fmt.Sprint(kv[i+1])
		fmt.Fprintf(b, " %s=%s", sanitizeKey(k), quoteIfSpace(v))
	}

	// Output
	fmt.Fprintln(l.out, b.String())
}
func (l *SimpleLogger) Infof(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	l.Info(msg)
}
func (l *SimpleLogger) Debugf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	l.Debug(msg)
}
func (l *SimpleLogger) Warnf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	l.Warn(msg)
}
func (l *SimpleLogger) Errorf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	l.Error(msg)
}
func (l *SimpleLogger) Debug(msg string, kv ...any) { l.log(LevelDebug, msg, kv...) }
func (l *SimpleLogger) Info(msg string, kv ...any)  { l.log(LevelInfo, msg, kv...) }
func (l *SimpleLogger) Warn(msg string, kv ...any)  { l.log(LevelWarn, msg, kv...) }
func (l *SimpleLogger) Error(msg string, kv ...any) { l.log(LevelError, msg, kv...) }
func (l *SimpleLogger) Fatal(msg string, kv ...any) { l.log(LevelError, msg, kv...); os.Exit(1) }

func caller() (string, int) {
	if _, file, line, ok := runtime.Caller(4); ok {
		short := file
		if idx := strings.LastIndex(file, string(os.PathSeparator)); idx >= 0 {
			short = file[idx+1:]
		}
		return short, line
	}
	return "?", 0
}

func escape(s string) string      { return strings.ReplaceAll(s, "\"", "'") }
func sanitizeKey(k string) string { return strings.ReplaceAll(k, " ", "_") }
func quoteIfSpace(v string) string {
	if strings.ContainsAny(v, " 	") {
		return fmt.Sprintf("\"%s\"", v)
	}
	return v
}

// Gin middleware for request logging
func GinRequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		latency := time.Since(start)
		Logger.Info("http_request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency_ms", latency.Milliseconds(),
			"ip", c.ClientIP(),
			"ua", c.Request.UserAgent(),
		)
	}
}
