// Package history keeps placement decisions in a JSON Lines file, one record per line.
package history

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"sync"
	"time"
)

type Record struct {
	ID       string    `json:"id"`
	Time     time.Time `json:"time"`
	Pod      string    `json:"pod"`
	Decision string    `json:"decision"`
}

type Store struct {
	mu   sync.Mutex
	path string
	seen map[string]bool
	all  []Record
}

// Open loads earlier records. A damaged line is skipped.
func Open(path string) (*Store, error) {
	s := &Store{path: path, seen: map[string]bool{}, all: []Record{}}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	in := bufio.NewScanner(f)
	for in.Scan() {
		var r Record
		if json.Unmarshal(in.Bytes(), &r) == nil && !s.seen[r.ID] {
			s.seen[r.ID] = true
			s.all = append(s.all, r)
		}
	}
	return s, in.Err()
}

// Add saves a record once per ID.
func (s *Store) Add(r Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen[r.ID] {
		return nil
	}
	f, err := os.OpenFile(s.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	line, _ := json.Marshal(r)
	_, err = f.Write(append(line, '\n'))
	if err = errors.Join(err, f.Close()); err == nil {
		s.seen[r.ID] = true
		s.all = append(s.all, r)
	}
	return err
}

func (s *Store) List() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Record{}, s.all...)
}
