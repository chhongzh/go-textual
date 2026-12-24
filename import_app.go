package textual

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"

	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// import_app.go is a Go port of textual/_import_app.py.
//
// Python imports an app from a module name or executes a .py file with
// runpy. Go cannot execute Python source or import arbitrary Python modules,
// so the Go equivalent resolves apps through a registry:
//
//	textual.RegisterAppImporter("myapp", func(args []string) (any, error) {
//	    return NewMyApp(args), nil
//	})
//	app, err := textual.ImportApp("myapp")
//
// A factory may return an app instance, a func() any constructor, or a
// map[string]any keyed by app name (mirroring Python's "app" or ":Name"
// lookup). Paths ending in .py are recognised (including python shebangs) and
// looked up in the registry by absolute path; if no importer is registered
// an AppFail is returned.

// AppFail is raised if an app could not be found for any reason (Python's
// AppFail).
type AppFail struct {
	Message string
}

// NewAppFail creates an AppFail error.
func NewAppFail(message string) *AppFail { return &AppFail{Message: message} }

// Error implements the error interface.
func (e *AppFail) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// AppFactory creates an app instance for ImportApp.
//
// args receives the remaining command line arguments (Python's sys.argv after
// the app path/import name).
type AppFactory func(args []string) (any, error)

var appImporters = struct {
	sync.RWMutex
	byName map[string]AppFactory
}{byName: map[string]AppFactory{}}

// RegisterAppImporter registers a factory for an import name (e.g. "myapp")
// or an absolute path to a .py app (e.g. "/path/to/app.py").
func RegisterAppImporter(name string, factory AppFactory) {
	appImporters.Lock()
	defer appImporters.Unlock()
	if factory == nil {
		delete(appImporters.byName, name)
		return
	}
	appImporters.byName[name] = factory
}

// UnregisterAppImporter removes a previously registered importer.
func UnregisterAppImporter(name string) {
	appImporters.Lock()
	defer appImporters.Unlock()
	delete(appImporters.byName, name)
}

// ClearAppImporters removes all registered app importers (used by tests).
func ClearAppImporters() {
	appImporters.Lock()
	defer appImporters.Unlock()
	appImporters.byName = map[string]AppFactory{}
}

// LookupAppImporter returns the factory registered for name, if any.
func LookupAppImporter(name string) (AppFactory, bool) {
	appImporters.RLock()
	defer appImporters.RUnlock()
	factory, ok := appImporters.byName[name]
	return factory, ok
}

// ShebangPython reports whether the given file looks like it is run with
// Python (Python's shebang_python).
func ShebangPython(candidate string) bool {
	file, err := os.Open(candidate)
	if err != nil {
		return false
	}
	defer file.Close()
	buffer := make([]byte, 4096)
	read, err := file.Read(buffer)
	if err != nil && read == 0 {
		return false
	}
	line := buffer[:read]
	// Match Python's binary readline(): up to and including the first \n.
	if index := strings.IndexByte(string(line), '\n'); index >= 0 {
		line = line[:index+1]
	}
	return len(line) >= 2 && line[0] == '#' && line[1] == '!' && strings.Contains(string(line), "python")
}

// ImportApp imports an app from a path or import name (Python's import_app).
//
// importName is a name registered with RegisterAppImporter, such as
// "myapp" or "myapp:MyApp", or a path ending with .py (optionally followed by
// ":name"). Remaining arguments after the first token are passed to the app
// factory and exposed via os.Args, mirroring Python's sys.argv update.
//
// Raises (returns) an *AppFail if the app could not be found for any reason.
func ImportApp(importName string) (any, error) {
	tokens, err := shlexSplit(importName, !Windows)
	if err != nil {
		return nil, NewAppFail(err.Error())
	}
	if len(tokens) == 0 {
		return nil, NewAppFail("empty import name")
	}
	first := tokens[0]
	argv := tokens[1:]

	drive, remainder := pySplitDrive(first)
	lib, name, hasName := remainder, "", false
	if cutLib, cutName, ok := strings.Cut(remainder, ":"); ok {
		lib = cutLib
		name = cutName
		hasName = true
	}
	if drive != "" {
		lib = filepath.Join(drive+string(os.PathSeparator), lib)
	}

	if strings.HasSuffix(lib, ".py") || ShebangPython(lib) {
		return importAppPath(lib, name, hasName, argv)
	}
	return importAppModule(lib, name, hasName, argv)
}

// importAppPath resolves an app from a .py path via the registry.
func importAppPath(lib, name string, hasName bool, argv []string) (any, error) {
	absolutePath, err := filepath.Abs(lib)
	if err != nil {
		return nil, NewAppFail(err.Error())
	}
	var factory AppFactory
	var found bool
	for _, key := range []string{absolutePath, lib, filepath.Clean(lib)} {
		if factory, found = LookupAppImporter(key); found {
			break
		}
	}
	if !found {
		return nil, NewAppFail(fmt.Sprintf("Unable to import app from %s: executing Python files is not supported; register a Go importer with RegisterAppImporter", txpycompat.StrRepr(lib)))
	}
	result, err := factory(argv)
	if err != nil {
		return nil, NewAppFail(err.Error())
	}
	os.Args = append([]string{absolutePath}, argv...)

	if hasName && name != "" {
		app, lookupErr := selectNamedApp(result, name)
		if lookupErr != nil {
			return nil, NewAppFail(fmt.Sprintf("App %s not found in %s", txpycompat.StrRepr(name), txpycompat.StrRepr(lib)))
		}
		result = app
	} else {
		selected, selectErr := importAppDefaultResult(result, lib)
		if selectErr != nil {
			return nil, selectErr
		}
		result = selected
	}
	app, instantiateErr := instantiateApp(result)
	if instantiateErr != nil {
		return nil, NewAppFail(instantiateErr.Error())
	}
	setAppBasePath(app, absolutePath)
	return app, nil
}

// importAppDefaultResult resolves the default app from an imported module
// result.
func importAppDefaultResult(result any, lib string) (any, error) {
	// "app" exists in globals, or is a map of globals; otherwise take the
	// mapped value.
	if app, err := selectNamedApp(result, "app"); err == nil && app != nil {
		return app, nil
	}
	values, ok := result.(map[string]any)
	if !ok {
		return result, nil
	}
	apps := make([]any, 0, len(values))
	for _, value := range values {
		if value != nil {
			apps = append(apps, value)
		}
	}
	switch len(apps) {
	case 0:
		return nil, NewAppFail(fmt.Sprintf("Unable to find app in %s, try specifying app with \"foo.py:app\"", txpycompat.StrRepr(lib)))
	case 1:
		return apps[0], nil
	default:
		return nil, NewAppFail(fmt.Sprintf("Multiple apps found %s, try specifying app with \"foo.py:app\"", txpycompat.StrRepr(lib)))
	}
}

// importAppModule resolves an app from a registered module/import name.
func importAppModule(lib, name string, hasName bool, argv []string) (any, error) {
	findApp := name
	if findApp == "" {
		findApp = "app"
	}
	var factory AppFactory
	var found bool
	if hasName {
		factory, found = LookupAppImporter(lib + ":" + name)
	}
	if !found {
		factory, found = LookupAppImporter(lib)
	}
	if !found {
		return nil, NewAppFail(fmt.Sprintf("Unable to find %s in %s", txpycompat.StrRepr(findApp), txpycompat.StrRepr(lib)))
	}
	result, err := factory(argv)
	if err != nil {
		return nil, NewAppFail(err.Error())
	}
	if hasName && name != "" {
		app, lookupErr := selectNamedApp(result, name)
		if lookupErr != nil {
			return nil, NewAppFail(fmt.Sprintf("Unable to find %s in %s", txpycompat.StrRepr(findApp), txpycompat.StrRepr(lib)))
		}
		result = app
	} else if app, lookupErr := selectNamedApp(result, findApp); lookupErr == nil {
		result = app
	}
	app, instantiateErr := instantiateApp(result)
	if instantiateErr != nil {
		return nil, NewAppFail(instantiateErr.Error())
	}
	os.Args = append([]string{lib}, argv...)
	return app, nil
}

// selectNamedApp extracts a named app from a map or named-app provider.
func selectNamedApp(result any, name string) (any, error) {
	if result == nil {
		return nil, fmt.Errorf("no app")
	}
	if values, ok := result.(map[string]any); ok {
		value, exists := values[name]
		if !exists {
			return nil, fmt.Errorf("app %q not found", name)
		}
		return value, nil
	}
	if provider, ok := result.(interface{ AppByName(string) (any, bool) }); ok {
		value, exists := provider.AppByName(name)
		if !exists {
			return nil, fmt.Errorf("app %q not found", name)
		}
		return value, nil
	}
	return nil, fmt.Errorf("no named app")
}

// instantiateApp calls constructor functions returned by factories.
func instantiateApp(app any) (any, error) {
	switch constructor := app.(type) {
	case nil:
		return nil, NewAppFail("app factory returned nil")
	case func() any:
		return constructor(), nil
	case func() (any, error):
		return constructor()
	}
	return app, nil
}

// setAppBasePath records the app's base path (Python sets app._BASE_PATH).
func setAppBasePath(app any, path string) {
	if provider, ok := app.(interface{ SetBasePath(string) }); ok {
		provider.SetBasePath(path)
		return
	}
	value := lookPathFieldTarget(app)
	if !value.IsValid() {
		return
	}
	for _, fieldName := range []string{"BasePath", "BASE_PATH", "_BASE_PATH"} {
		field := value.FieldByName(fieldName)
		if field.IsValid() && field.CanSet() && field.Kind() == reflect.String {
			field.SetString(path)
			return
		}
	}
}

// lookPathFieldTarget dereferences app to a settable struct value.
func lookPathFieldTarget(app any) reflect.Value {
	if app == nil {
		return reflect.Value{}
	}
	value := reflect.ValueOf(app)
	for value.IsValid() && (value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) {
		if value.IsNil() {
			return reflect.Value{}
		}
		value = value.Elem()
	}
	if value.IsValid() && value.Kind() == reflect.Struct && value.CanSet() {
		return value
	}
	return reflect.Value{}
}

// pySplitDrive splits a Windows-style drive prefix from a path (Python's
// os.path.splitdrive on Windows).
func pySplitDrive(path string) (drive, rest string) {
	if len(path) >= 2 && importIsASCIILetter(path[0]) && path[1] == ':' {
		return path[:2], path[2:]
	}
	if len(path) >= 2 && path[0] == '\\' && path[1] == '\\' {
		// UNC path: \\server\share
		index := 2
		for index < len(path) && path[index] != '\\' {
			index++
		}
		if index < len(path) {
			index++
			for index < len(path) && path[index] != '\\' {
				index++
			}
			return path[:index], path[index:]
		}
		return path, ""
	}
	return "", path
}

// importIsASCIILetter reports whether b is an ASCII letter.
func importIsASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// shlexSplit splits s like Python's shlex.split(s, posix=posix).
//
// It supports single and double quotes and backslash escapes in POSIX mode;
// in non-POSIX mode (used on Windows) quotes and backslashes are kept
// literally and only whitespace separates tokens. Comments are not
// recognised.
func shlexSplit(s string, posix bool) ([]string, error) {
	if !posix {
		return strings.Fields(s), nil
	}
	var tokens []string
	var current strings.Builder
	inToken := false
	tokenStart := 0
	runes := []rune(s)
	for index := 0; index < len(runes); index++ {
		character := runes[index]
		switch character {
		case ' ', '\t', '\r', '\n':
			if inToken {
				tokens = append(tokens, current.String())
				current.Reset()
				inToken = false
			}
		case '\'':
			inToken = true
			closed := false
			for index++; index < len(runes); index++ {
				if runes[index] == '\'' {
					closed = true
					break
				}
				current.WriteRune(runes[index])
			}
			if !closed {
				return nil, fmt.Errorf("no closing quotation at position %d", tokenStart)
			}
		case '"':
			inToken = true
			closed := false
			for index++; index < len(runes); index++ {
				inner := runes[index]
				if inner == '"' {
					closed = true
					break
				}
				if inner == '\\' && index+1 < len(runes) {
					next := runes[index+1]
					if next == '"' || next == '\\' {
						current.WriteRune(next)
						index++
						continue
					}
				}
				current.WriteRune(inner)
			}
			if !closed {
				return nil, fmt.Errorf("no closing quotation at position %d", tokenStart)
			}
		case '\\':
			inToken = true
			if index+1 < len(runes) {
				index++
				current.WriteRune(runes[index])
			}
		default:
			if !inToken {
				tokenStart = index
			}
			inToken = true
			current.WriteRune(character)
		}
	}
	if inToken {
		tokens = append(tokens, current.String())
	}
	return tokens, nil
}
