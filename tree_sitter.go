package textual

import (
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// tree_sitter.go is a Go port of textual/_tree_sitter.py.
//
// Python optionally imports the tree_sitter package and loads per-language
// grammar modules (tree_sitter_<language>). Go has no tree-sitter binding in
// this port, so tree-sitter support is unavailable by default: TreeSitter is
// false and GetLanguage returns nil, mirroring the ImportError branch of the
// Python module.
//
// The Go equivalent of importing a grammar module is registering a language
// loader with RegisterLanguageLoader; GetLanguage then caches the loaded
// language.

import "sync"

// TreeSitter reports whether tree-sitter support is available (Python's
// TREE_SITTER). It is false unless a language loader has been registered.
var TreeSitter = false

var (
	treeSitterLanguageCacheMu sync.Mutex
	treeSitterLanguageCache   = map[string]any{}
	treeSitterLanguageLoaders = map[string]func() (any, error){}
)

// RegisterLanguageLoader registers a loader for the named language (the Go
// equivalent of a tree_sitter_<language> module). It enables tree-sitter
// support (TreeSitter becomes true).
func RegisterLanguageLoader(languageName string, loader func() (any, error)) {
	treeSitterLanguageCacheMu.Lock()
	defer treeSitterLanguageCacheMu.Unlock()
	treeSitterLanguageLoaders[languageName] = loader
	TreeSitter = true
}

// GetLanguage gets the tree-sitter language for the given language name, or
// nil if it is not available (Python's get_language).
//
// Languages are loaded once and cached. If a loader returns an error (or
// panics), GetLanguage returns nil, mirroring Python's OSError/AttributeError
// handling.
func GetLanguage(languageName string) any {
	treeSitterLanguageCacheMu.Lock()
	if language, ok := treeSitterLanguageCache[languageName]; ok {
		treeSitterLanguageCacheMu.Unlock()
		return language
	}
	loader := treeSitterLanguageLoaders[languageName]
	treeSitterLanguageCacheMu.Unlock()
	if loader == nil {
		return nil
	}
	language, err := treeSitterSafeLoad(loader)
	if err != nil {
		return nil
	}
	treeSitterLanguageCacheMu.Lock()
	treeSitterLanguageCache[languageName] = language
	treeSitterLanguageCacheMu.Unlock()
	return language
}

// treeSitterSafeLoad invokes loader, converting panics to errors that keep the
// panic value and the captured Go stack.
func treeSitterSafeLoad(loader func() (any, error)) (language any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			language = nil
			err = txtexterrors.TextualPanicError(recovered)
		}
	}()
	return loader()
}
