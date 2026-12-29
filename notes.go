package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Only active first stages accept notes. Persist each accepted note before acknowledging it.
var notes = struct {
	sync.Mutex
	open map[string]bool
}{open: make(map[string]bool)}

func acceptNotes(root string, open bool) {
	notes.Lock()
	defer notes.Unlock()
	if open {
		notes.open[root] = true
	} else {
		delete(notes.open, root)
	}
}

func addNote(root, text string) error {
	notes.Lock()
	defer notes.Unlock()
	if !notes.open[root] {
		return fmt.Errorf("目前沒有可補充需求的第一輪任務。")
	}
	f, e := os.OpenFile(filepath.Join(root, "notes.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = fmt.Fprintln(f, text)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	return closeErr
}
