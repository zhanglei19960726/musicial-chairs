package configwatch

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Handler is invoked after a watched config file is written or updated.
type Handler func(name string, data []byte)

type Watcher struct {
	dir      string
	handler  Handler
	watcher  *fsnotify.Watcher
	mu       sync.Mutex
	debounce map[string]*time.Timer
	exts     []string
}

func New(dir string, handler Handler, exts ...string) (*Watcher, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	if len(exts) == 0 {
		exts = []string{".yaml", ".yml", ".bytes"}
	}
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{
		dir:      abs,
		handler:  handler,
		watcher:  fw,
		debounce: make(map[string]*time.Timer),
		exts:     exts,
	}
	if err := fw.Add(abs); err != nil {
		_ = fw.Close()
		return nil, err
	}
	return w, nil
}

func (w *Watcher) match(name string) bool {
	lower := strings.ToLower(name)
	for _, ext := range w.exts {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func (w *Watcher) LoadAll() error {
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return err
	}
	for _, ent := range entries {
		if ent.IsDir() || !w.match(ent.Name()) {
			continue
		}
		if err := w.reload(ent.Name()); err != nil {
			log.Printf("[configwatch] load %s failed: %v", ent.Name(), err)
		}
	}
	return nil
}

func (w *Watcher) Run(done <-chan struct{}) {
	for {
		select {
		case <-done:
			_ = w.watcher.Close()
			return
		case err, ok := <-w.watcher.Errors:
			if ok && err != nil {
				log.Printf("[configwatch] watcher error: %v", err)
			}
		case ev, ok := <-w.watcher.Events:
			if !ok {
				return
			}
			name := filepath.Base(ev.Name)
			if !w.match(name) {
				continue
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
				continue
			}
			w.scheduleReload(name)
		}
	}
}

func (w *Watcher) scheduleReload(name string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if t, ok := w.debounce[name]; ok {
		t.Stop()
	}
	w.debounce[name] = time.AfterFunc(200*time.Millisecond, func() {
		if err := w.reload(name); err != nil {
			log.Printf("[configwatch] reload %s failed: %v", name, err)
		}
	})
}

func (w *Watcher) reload(name string) error {
	data, err := os.ReadFile(filepath.Join(w.dir, name))
	if err != nil {
		return err
	}
	w.handler(name, data)
	log.Printf("[configwatch] applied %s (%d bytes)", name, len(data))
	return nil
}
