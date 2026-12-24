package textual

// path.go is a Go port of textual/_path.py.
//
// Python paths are pathlib.Path objects. Go uses strings (and filepath) for
// paths, so the CSSPathType union (str | PurePath | list[str | PurePath]) is
// represented as `any` accepting a string, a fmt.Stringer, or a slice of
// either.

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
)

// CSSPathType is the Go equivalent of Python's CSSPathType type alias: a
// string, a path-like value (fmt.Stringer), or a slice of strings/path-likes.
type CSSPathType = any

// CSSPathError is returned when supplied CSS path(s) are invalid (Python's
// CSSPathError exception).
type CSSPathError struct {
	Message string
}

// NewCSSPathError creates a CSSPathError.
func NewCSSPathError(message string) *CSSPathError {
	return &CSSPathError{Message: message}
}

// Error implements the error interface.
func (e *CSSPathError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// cssPathSingle converts a single path value to a string.
func cssPathSingle(value any) (string, bool) {
	switch path := value.(type) {
	case string:
		return path, true
	case fmt.Stringer:
		if path == nil {
			return "", false
		}
		return path.String(), true
	}
	return "", false
}

// CSSPathTypeAsList normalizes the supplied CSSPathType into a list of paths
// (Python's _css_path_type_as_list).
//
// It returns a *CSSPathError if the argument has the wrong format.
func CSSPathTypeAsList(cssPath any) ([]string, error) {
	switch value := cssPath.(type) {
	case CSSFS:
		return append([]string(nil), value.Paths...), nil
	case *CSSFS:
		if value == nil {
			return nil, NewCSSPathError("Expected a str, Path or list[str | Path] for the CSS_PATH.")
		}
		return append([]string(nil), value.Paths...), nil
	case interface{ CSSPaths() []string }:
		if value == nil {
			break
		}
		if rv := reflect.ValueOf(value); rv.Kind() == reflect.Pointer && rv.IsNil() {
			break
		}
		return append([]string(nil), value.CSSPaths()...), nil
	}
	switch value := cssPath.(type) {
	case string:
		return []string{value}, nil
	case fmt.Stringer:
		if value == nil {
			break
		}
		if rv := reflect.ValueOf(value); rv.Kind() == reflect.Pointer && rv.IsNil() {
			break
		}
		return []string{value.String()}, nil
	case []string:
		paths := make([]string, len(value))
		copy(paths, value)
		return paths, nil
	case []any:
		paths := make([]string, 0, len(value))
		for _, item := range value {
			path, ok := cssPathSingle(item)
			if !ok {
				return nil, NewCSSPathError("Expected a str, Path or list[str | Path] for the CSS_PATH.")
			}
			paths = append(paths, path)
		}
		return paths, nil
	}
	// Handle typed slices of path-like values (e.g. []MyPath) via reflection.
	rv := reflect.ValueOf(cssPath)
	if rv.IsValid() && (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) {
		paths := make([]string, 0, rv.Len())
		for index := 0; index < rv.Len(); index++ {
			path, ok := cssPathSingle(rv.Index(index).Interface())
			if !ok {
				return nil, NewCSSPathError("Expected a str, Path or list[str | Path] for the CSS_PATH.")
			}
			paths = append(paths, path)
		}
		return paths, nil
	}
	return nil, NewCSSPathError("Expected a str, Path or list[str | Path] for the CSS_PATH.")
}

// CSSPathTypeAsListUnchecked is CSSPathTypeAsList but treats invalid input as
// an empty list, for callers that validated paths earlier.
func CSSPathTypeAsListUnchecked(cssPath any) []string {
	paths, err := CSSPathTypeAsList(cssPath)
	if err != nil {
		return nil
	}
	return paths
}

// CSSBasePathProvider is implemented by objects that provide a base path for
// relative CSS paths (Python's `_BASE_PATH` attribute).
type CSSBasePathProvider interface {
	BasePath() string
}

// cssBasePathOf extracts the base path of obj (Python: getattr(obj,
// "_BASE_PATH", None), or inspect.getfile(obj.__class__)).
func cssBasePathOf(obj any) (string, bool) {
	if obj == nil {
		return "", false
	}
	if provider, ok := obj.(CSSBasePathProvider); ok {
		if base := provider.BasePath(); base != "" {
			return base, true
		}
	}
	rv := reflect.ValueOf(obj)
	for rv.IsValid() && (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) {
		if rv.IsNil() {
			return "", false
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() || rv.Kind() != reflect.Struct {
		return "", false
	}
	for _, name := range []string{"BasePath", "BASE_PATH", "_BASE_PATH"} {
		field := rv.FieldByName(name)
		if !field.IsValid() || !field.CanInterface() {
			continue
		}
		switch value := field.Interface().(type) {
		case string:
			if value != "" {
				return value, true
			}
		case *string:
			if value != nil && *value != "" {
				return *value, true
			}
		case fmt.Stringer:
			if value != nil && value.String() != "" {
				return value.String(), true
			}
		}
	}
	// Go has no inspect.getfile equivalent for types. Callers may register a
	// base path for a type with RegisterCSSBasePath.
	typ := reflect.TypeOf(obj)
	if typ != nil && typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ != nil {
		cssBasePathRegistryMu.RLock()
		base, ok := cssBasePathRegistry[typ]
		cssBasePathRegistryMu.RUnlock()
		if ok {
			return base, true
		}
	}
	return "", false
}

// MakePathObjectRelative converts the supplied path to a path relative to a
// given object (Python's _make_path_object_relative).
//
// If the supplied path is absolute it is returned (cleaned) unchanged.
// Otherwise it is resolved relative to the object's base path (the
// `_BASE_PATH` attribute, a BasePath() method, or a registered type base
// path); when no base path is known the current working directory is used.
func MakePathObjectRelative(path string, obj any) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	basePath, ok := cssBasePathOf(obj)
	if !ok {
		basePath = "."
	}
	baseDir := basePath
	// Python treats _BASE_PATH as the path of the defining file, so its
	// parent directory is used. Callers may set a directory directly; if the
	// base path exists and is a directory it is used as-is.
	if info, err := os.Stat(basePath); err == nil && !info.IsDir() {
		baseDir = filepath.Dir(basePath)
	} else if err != nil && filepath.Ext(basePath) != "" {
		baseDir = filepath.Dir(basePath)
	}
	joined := filepath.Join(baseDir, path)
	resolved, err := filepath.Abs(joined)
	if err != nil {
		return "", fmt.Errorf("resolve path %s: %w", joined, err)
	}
	if evaluated, err := filepath.EvalSymlinks(resolved); err == nil {
		resolved = evaluated
	}
	return resolved, nil
}

// cssBasePathRegistry stores base paths registered for types (the Go
// equivalent of a class's module file for relative CSS path resolution).
var (
	cssBasePathRegistryMu sync.RWMutex
	cssBasePathRegistry   = map[reflect.Type]string{}
)

// RegisterCSSBasePath registers the base path (typically a source file path
// or directory) for values of the type of example (a zero value or pointer).
func RegisterCSSBasePath(example any, basePath string) {
	typ := reflect.TypeOf(example)
	if typ == nil {
		return
	}
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	cssBasePathRegistryMu.Lock()
	cssBasePathRegistry[typ] = basePath
	cssBasePathRegistryMu.Unlock()
}
