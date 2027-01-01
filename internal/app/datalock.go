package app

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type dataLock struct {
	file *os.File
	once sync.Once
}

func lockData(dir string) (*dataLock, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	name := filepath.Join(dir, ".gochat.lock")
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if os.IsExist(err) {
		f, err = os.OpenFile(name, os.O_RDWR, 0600)
	} else if err == nil {
		if info, e := os.Stat(dir); e == nil {
			if e = preserveOwner(name, info); e != nil {
				f.Close()
				return nil, e
			}
		}
	}

	if err != nil {
		return nil, err
	}
	if err = tryFileLock(f); err != nil {
		f.Close()
		return nil, errors.New("GoChat data directory is locked by another instance; stop the service before restoring")
	}
	return &dataLock{file: f}, nil
}
func (l *dataLock) Close() { l.once.Do(func() { unlockFile(l.file); l.file.Close() }) }
