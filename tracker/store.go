package tracker

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

//go:embed example.json
var example []byte

// Store keeps the tracker in one readable JSON file. The window and the
// website can be open together: every change re-reads the file under a lock.
type Store struct {
	dir  string
	mu   sync.Mutex
	undo []undoStep
	now  func() time.Time
}

type undoStep struct {
	rev    int
	before []byte
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, now: time.Now}
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if _, err := os.Stat(s.file()); errors.Is(err, fs.ErrNotExist) {
		if err := s.write(example); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) file() string { return filepath.Join(s.dir, "tracker.json") }

func (s *Store) lock() (func(), error) {
	p := filepath.Join(s.dir, "tracker.lock")
	for start := time.Now(); ; time.Sleep(15 * time.Millisecond) {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			f.Close()
			return func() { os.Remove(p) }, nil
		}
		// A program that crashed mid-save leaves its lock behind.
		if fi, e := os.Stat(p); e == nil && time.Since(fi.ModTime()) > 10*time.Second {
			os.Remove(p)
			continue
		}
		if time.Since(start) > 3*time.Second {
			return nil, fmt.Errorf("cannot save in %s: %w", s.dir, err)
		}
	}
}

func (s *Store) write(b []byte) error { return replaceFile(s.file(), b) }

func replaceFile(name string, b []byte) error {
	tmp := name + ".new"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	// Windows refuses the swap while another program is reading the file.
	for i := 0; ; i++ {
		if err = os.Rename(tmp, name); err == nil || i == 40 {
			return err
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func (s *Store) read() (*Doc, []byte, error) {
	b, err := os.ReadFile(s.file())
	if err != nil {
		return nil, nil, err
	}
	d, err := parse(b)
	if err != nil {
		return nil, nil, fmt.Errorf("tracker.json cannot be read (%v). Nothing was changed. Daily copies are in %s", err, filepath.Join(s.dir, "backups"))
	}
	return d, b, nil
}

// backup keeps the first version of each day, for the last 30 days used.
func (s *Store) backup(b []byte) error {
	dir := filepath.Join(s.dir, "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p := filepath.Join(dir, "tracker-"+s.now().Format("2006-01-02")+".json")
	if _, err := os.Stat(p); err == nil {
		return nil
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		return err
	}
	old, _ := filepath.Glob(filepath.Join(dir, "tracker-????-??-??.json"))
	sort.Strings(old)
	for len(old) > 30 {
		os.Remove(old[0])
		old = old[1:]
	}
	return nil
}

func (s *Store) Get() (*Doc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	d, _, err := s.read()
	return d, err
}

func (s *Store) Do(o Op) (*Doc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	d, before, err := s.read()
	if err != nil {
		return nil, err
	}
	if err := s.backup(before); err != nil {
		return nil, err
	}
	rev := d.Rev + 1
	if o.Op == "undo" {
		n := len(s.undo)
		if n == 0 {
			return nil, errors.New("there is nothing to undo")
		}
		if s.undo[n-1].rev != d.Rev {
			s.undo = nil
			return nil, errors.New("something else changed since then, so undo is not safe")
		}
		last := s.undo[n-1]
		s.undo = s.undo[:n-1]
		if d, err = parse(last.before); err != nil {
			return nil, err
		}
		d.Rev = rev
		// The version before this one can now be undone from the new number.
		if n > 1 {
			s.undo[n-2].rev = rev
		}
	} else {
		if err := apply(d, o, s.now()); err != nil {
			return nil, err
		}
		d.Rev = rev
	}
	b, err := d.bytes()
	if err != nil {
		return nil, err
	}
	if err := s.write(b); err != nil {
		return nil, err
	}
	if o.Op != "undo" {
		s.undo = append(s.undo, undoStep{rev, before})
		if len(s.undo) > 50 {
			s.undo = s.undo[1:]
		}
	}
	return d, nil
}
