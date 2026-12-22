package builddata

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DocumentSink consumes each rendered document before the next one is built.
// The collecting implementation retains the existing Build API for callers.
type DocumentSink interface {
	Put(string, []byte) error
	Count() int
}

type collectingSink map[string][]byte

func (s collectingSink) Put(name string, raw []byte) error {
	if _, exists := s[name]; exists {
		return fmt.Errorf("duplicate output %s", name)
	}
	s[name] = raw
	return nil
}

func (s collectingSink) Count() int { return len(s) }

func putDocument(sink DocumentSink, name string, value any) error {
	raw, err := RenderDocument(value)
	if err != nil {
		return err
	}
	return sink.Put(name, raw)
}

func outputRelativePath(name string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" ||
		strings.ContainsRune(clean, 0) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe output %s", name)
	}
	return clean, nil
}

type writingSink struct {
	root string
	seen map[string]struct{}
}

func newWritingSink(root string) *writingSink {
	return &writingSink{root: root, seen: map[string]struct{}{}}
}

func (s *writingSink) Put(name string, raw []byte) error {
	if _, exists := s.seen[name]; exists {
		return fmt.Errorf("duplicate output %s", name)
	}
	clean, err := outputRelativePath(name)
	if err != nil {
		return err
	}
	p := filepath.Join(s.root, clean)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		return err
	}
	s.seen[name] = struct{}{}
	return nil
}

func (s *writingSink) Count() int { return len(s.seen) }

type compareSink struct {
	onDisk map[string]string
	seen   map[string]struct{}
	drift  []string
}

func newCompareSink(root string) (*compareSink, error) {
	s := &compareSink{onDisk: map[string]string{}, seen: map[string]struct{}{}, drift: []string{}}
	if _, err := os.Stat(root); err == nil {
		err = filepath.WalkDir(root, func(p string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
				relative, err := filepath.Rel(root, p)
				if err != nil {
					return err
				}
				s.onDisk[filepath.ToSlash(relative)] = p
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

func (s *compareSink) Put(name string, expected []byte) error {
	if _, exists := s.seen[name]; exists {
		return fmt.Errorf("duplicate output %s", name)
	}
	s.seen[name] = struct{}{}
	p, exists := s.onDisk[name]
	if !exists {
		s.drift = append(s.drift, "缺失 "+name)
		return nil
	}
	actual, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	if !bytes.Equal(comparable(actual, name), comparable(expected, name)) {
		s.drift = append(s.drift, "内容不同 "+name)
	}
	delete(s.onDisk, name)
	return nil
}

func (s *compareSink) Count() int { return len(s.seen) }

func (s *compareSink) finish() []string {
	for name := range s.onDisk {
		s.drift = append(s.drift, "多余 "+name)
	}
	sort.Strings(s.drift)
	return s.drift
}
