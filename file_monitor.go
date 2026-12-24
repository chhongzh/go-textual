package textual

// file_monitor.go is a faithful Go port of textual/file_monitor.py.

import (
	"os"
	"sort"
)

// FileMonitor monitors files for changes and invokes a callback when it does
// (Python's FileMonitor).
type FileMonitor struct {
	paths    map[string]struct{}
	callback func() error
	modified float64
}

// NewFileMonitor creates a FileMonitor for the given file paths (Python's
// FileMonitor(paths, callback)).
//
// callback is invoked if any of the paths change.
func NewFileMonitor(paths []string, callback func() error) *FileMonitor {
	monitor := &FileMonitor{
		paths:    make(map[string]struct{}, len(paths)),
		callback: callback,
	}
	for _, path := range paths {
		monitor.paths[path] = struct{}{}
	}
	monitor.modified = monitor.getLastModifiedTime()
	return monitor
}

// Paths returns the monitored paths in sorted order.
func (f *FileMonitor) Paths() []string {
	paths := make([]string, 0, len(f.paths))
	for path := range f.paths {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// Callback returns the callback invoked on change.
func (f *FileMonitor) Callback() func() error { return f.callback }

// getLastModifiedTime gets the most recent modified time out of all files
// being watched (Python's FileMonitor._get_last_modified_time).
func (f *FileMonitor) getLastModifiedTime() float64 {
	modifiedTime := 0.0
	for path := range f.paths {
		info, err := os.Stat(path)
		if err != nil {
			// Python treats FileNotFoundError as 0; other stat errors are
			// treated the same way here for robustness.
			continue
		}
		value := float64(info.ModTime().UnixNano()) / 1e9
		if value > modifiedTime {
			modifiedTime = value
		}
	}
	return modifiedTime
}

// Check checks the monitored files (Python's FileMonitor.check). It returns
// true if any were changed since the last modification time.
func (f *FileMonitor) Check() bool {
	modified := f.getLastModifiedTime()
	changed := modified != f.modified
	f.modified = modified
	return changed
}

// AddPaths adds paths to start being monitored (Python's
// FileMonitor.add_paths).
func (f *FileMonitor) AddPaths(paths ...string) {
	if f.paths == nil {
		f.paths = make(map[string]struct{}, len(paths))
	}
	for _, path := range paths {
		f.paths[path] = struct{}{}
	}
}

// Call checks the files and invokes the callback when they changed (Python's
// FileMonitor.__call__ coroutine).
func (f *FileMonitor) Call() error {
	if f.Check() {
		return f.OnChange()
	}
	return nil
}

// OnChange is called when any of the monitored files change (Python's
// FileMonitor.on_change). It invokes the callback.
func (f *FileMonitor) OnChange() error {
	return runTypedCallback(f.callback)
}
