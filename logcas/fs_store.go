package logcas

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type LocalFSStore struct {
	framing
	root  string
	locks [256]sync.Mutex
}

func NewLocalFSStore(root string) (*LocalFSStore, error) {
	if err := os.MkdirAll(root, 0775); err != nil {
		return nil, err
	}
	return &LocalFSStore{root: root, framing: newFraming()}, nil
}

func (s *LocalFSStore) path(h string) string { return filepath.Join(s.root, key(h)) }
func (s *LocalFSStore) Close() error         { return s.close() }
func (s *LocalFSStore) PutIfAbsent(ctx context.Context, h string, b []byte, raw bool) (bool, error) {
	if !valid(h) || digest(b) != h {
		return false, errInvalid
	}
	mu := &s.locks[shardIndex(h)]
	mu.Lock()
	defer mu.Unlock()
	if e := s.touch(ctx, h); !errors.Is(e, ErrNotFound) {
		return false, e
	}
	p := s.path(h)
	dir := filepath.Dir(p)
	// Restore group write permission when the process umask is 0022.
	for _, path := range []string{filepath.Dir(dir), dir} {
		if e := os.Mkdir(path, 0775); e == nil {
			if e = os.Chmod(path, 0775); e != nil {
				return false, e
			}
		} else if !errors.Is(e, os.ErrExist) {
			return false, e
		}
	}
	f, e := os.CreateTemp(dir, ".tmp")
	if e != nil {
		return false, e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(s.frame(b, raw))
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return false, e
	}
	if e = os.Chmod(f.Name(), 0664); e != nil {
		return false, e
	}
	if e = s.touch(ctx, h); !errors.Is(e, ErrNotFound) {
		return false, e
	}
	if e = os.Rename(f.Name(), p); e != nil {
		return false, e
	}
	return true, nil
}

func (s *LocalFSStore) Touch(ctx context.Context, h string) error {
	if !valid(h) {
		return errInvalid
	}
	mu := &s.locks[shardIndex(h)]
	mu.Lock()
	defer mu.Unlock()
	return s.touch(ctx, h)
}

func (s *LocalFSStore) touch(ctx context.Context, h string) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	now := time.Now()
	e := os.Chtimes(s.path(h), now, now)
	if errors.Is(e, os.ErrNotExist) {
		return ErrNotFound
	}
	return e
}

func (s *LocalFSStore) Get(ctx context.Context, h string) ([]byte, error) {
	if !valid(h) {
		return nil, errInvalid
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	b, e := os.ReadFile(s.path(h))
	if errors.Is(e, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if e != nil {
		return nil, e
	}
	return s.decode(h, b)
}

func (s *LocalFSStore) SweepExpired(ctx context.Context, cutoff time.Time) (n, size int64, err error) {
	err = filepath.WalkDir(s.root, func(p string, d fs.DirEntry, e error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(e, os.ErrNotExist) {
			return nil
		}
		if e != nil {
			return e
		}
		if d.IsDir() || !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".tmp") {
			return nil
		}
		rel, e := filepath.Rel(s.root, p)
		if e != nil {
			return e
		}
		if !blobKey(filepath.ToSlash(rel)) {
			return nil
		}
		mu := &s.locks[shardIndex(d.Name())]
		mu.Lock()
		defer mu.Unlock()
		info, e := os.Stat(p)
		if errors.Is(e, os.ErrNotExist) {
			return nil
		}
		if e != nil {
			return e
		}
		if info.ModTime().Before(cutoff) {
			if e = os.Remove(p); errors.Is(e, os.ErrNotExist) {
				return nil
			}
			if e != nil {
				return e
			}
			n++
			size += info.Size()
		}
		return nil
	})
	return
}
