package textual

// log.go replaces the Python Logger port (textual/_log.py and the Logger class
// from textual/__init__.py) with Go's standard log/slog.
//
// An App owns a *slog.Logger (App.SlogLogger). Records are handled by
// AppLogHandler, which formats them in Textual's log format and writes them to
// the configured log writer, the TEXTUAL_LOG file, and a connected devtools
// sink.

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
)

// LogSink receives formatted log records forwarded by AppLogHandler (for
// example a devtools client). level is the slog level of the record.
type LogSink interface {
	Log(level slog.Level, message string)
}

// logAttrGroupPrefix joins nested slog groups with dots.
func logAttrGroupPrefix(groups []string) string {
	if len(groups) == 0 {
		return ""
	}
	return strings.Join(groups, ".") + "."
}

// appendSlogAttr appends attr to builder as " key=value", prefixing the
// current slog group path.
func appendSlogAttr(builder *strings.Builder, prefix string, attr slog.Attr) {
	attr.Value = attr.Value.Resolve()
	if attr.Key == "" && attr.Value.Kind() == slog.KindGroup {
		for _, nested := range attr.Value.Group() {
			appendSlogAttr(builder, prefix, nested)
		}
		return
	}
	builder.WriteByte(' ')
	builder.WriteString(prefix)
	builder.WriteString(attr.Key)
	builder.WriteByte('=')
	builder.WriteString(fmt.Sprint(attr.Value.Any()))
}

// FormatLogRecord formats a slog record in Textual's log format: the message
// followed by each attribute as " key=value". Handler attributes come first,
// then record attributes; group prefixes are dot-joined.
func FormatLogRecord(record slog.Record, attrs []slog.Attr, groups []string) string {
	var builder strings.Builder
	builder.WriteString(record.Message)
	prefix := logAttrGroupPrefix(groups)
	for _, attr := range attrs {
		appendSlogAttr(&builder, prefix, attr)
	}
	record.Attrs(func(attr slog.Attr) bool {
		appendSlogAttr(&builder, prefix, attr)
		return true
	})
	return builder.String()
}

// AppLogHandler is a slog.Handler that writes Textual-formatted log records.
//
// Each record is written to the app's log writer (or appended to TEXTUAL_LOG
// when set) and forwarded to a connected devtools LogSink. When the app is in
// debug mode and no writer, file or sink is available, the record is printed
// to stdout.
type AppLogHandler struct {
	app    *App
	writer io.Writer
	level  slog.Level
	attrs  []slog.Attr
	groups []string
}

// NewAppLogHandler creates a slog.Handler for app. writer may be nil; the
// TEXTUAL_LOG file is used instead when configured.
func NewAppLogHandler(app *App, writer io.Writer, level slog.Level) *AppLogHandler {
	return &AppLogHandler{app: app, writer: writer, level: level}
}

// Enabled implements slog.Handler.
func (h *AppLogHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level
}

// Handle implements slog.Handler.
func (h *AppLogHandler) Handle(ctx context.Context, record slog.Record) error {
	message := FormatLogRecord(record, h.attrs, h.groups)
	wrote := false
	if h.writer != nil {
		_, _ = io.WriteString(h.writer, message+"\n")
		wrote = true
	} else if LogFile != nil && *LogFile != "" {
		if file, err := os.OpenFile(*LogFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, _ = io.WriteString(file, message+"\n")
			_ = file.Close()
			wrote = true
		}
	}
	if sink := h.app.logSink(); sink != nil {
		sink.Log(record.Level, message)
		wrote = true
	}
	if !wrote && h.app != nil && h.app.Debug() {
		fmt.Fprintln(os.Stdout, message)
	}
	return nil
}

// WithAttrs implements slog.Handler.
func (h *AppLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clone := *h
	clone.attrs = append(append([]slog.Attr(nil), h.attrs...), attrs...)
	return &clone
}

// WithGroup implements slog.Handler.
func (h *AppLogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	clone := *h
	clone.groups = append(append([]string(nil), h.groups...), name)
	return &clone
}

var _ slog.Handler = (*AppLogHandler)(nil)
