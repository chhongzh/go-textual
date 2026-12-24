package textual

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
)

// logging.go replaces the Python logging.Handler port (textual/logging.py)
// with a log/slog.Handler.
//
// TextualHandler routes records to the active App's SlogLogger (found through
// context.Context via ActiveApp, Go's equivalent of Python's active_app
// context variable). When there is no active app, records are written to
// stderr or stdout, depending on configuration.

// TextualHandler is a slog.Handler for Textual apps. Records are forwarded to
// the active app's slog logger when one is present in the context, and written
// to stderr or stdout otherwise.
type TextualHandler struct { //nolint:revive // name mirrors Python's textual.logging.TextualHandler
	// Stderr logs to stderr when there is no active app.
	Stderr bool
	// Stdout logs to stdout when there is no active app.
	Stdout bool
	// Level is the minimum level handled (default slog.LevelInfo).
	Level slog.Level

	attrs  []slog.Attr
	groups []string
}

// NewTextualHandler creates a TextualHandler. When stderr and stdout are both
// false, records with no active app are discarded.
func NewTextualHandler(stderr bool, stdout bool) *TextualHandler {
	return &TextualHandler{Stderr: stderr, Stdout: stdout}
}

// DefaultTextualHandler returns a TextualHandler that logs to stderr, not
// stdout.
func DefaultTextualHandler() *TextualHandler {
	return &TextualHandler{Stderr: true, Stdout: false}
}

// Emit handles a plain message in ctx.
func (h *TextualHandler) Emit(ctx context.Context, message string) {
	if ctx == nil {
		ctx = context.Background()
	}
	if app, ok := txappctx.ActiveApp.Get(ctx); ok && app != nil {
		if provider, ok := app.(interface{ AppBase() *App }); ok && provider.AppBase() != nil {
			provider.AppBase().SlogLogger().Info(message)
			return
		}
	}
	if h.Stderr {
		fmt.Fprintln(os.Stderr, message)
	} else if h.Stdout {
		fmt.Fprintln(os.Stdout, message)
	}
}

// Enabled implements slog.Handler.
func (h *TextualHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.Level
}

// Handle implements slog.Handler.
func (h *TextualHandler) Handle(ctx context.Context, record slog.Record) error {
	h.Emit(ctx, FormatLogRecord(record, h.attrs, h.groups))
	return nil
}

// WithAttrs implements slog.Handler.
func (h *TextualHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clone := *h
	clone.attrs = append(append([]slog.Attr(nil), h.attrs...), attrs...)
	return &clone
}

// WithGroup implements slog.Handler.
func (h *TextualHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	clone := *h
	clone.groups = append(append([]string(nil), h.groups...), name)
	return &clone
}

// Compile-time check that TextualHandler implements slog.Handler.
var _ slog.Handler = (*TextualHandler)(nil)
