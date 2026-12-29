package panel

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Work on all files of a large website takes minutes. It is done while other changes go
// on, so two things must not work on the same files at once.

var fileWork sync.Map // domain → true

var errFilesBusy = errors.New("hostQ is already working on the files of this website. Try again in a moment")

func workOnFiles(domain string) (done func(), err error) {
	if _, busy := fileWork.LoadOrStore(domain, true); busy {
		return nil, errFilesBusy
	}
	return func() { fileWork.Delete(domain) }, nil
}

// trashDir takes the folder of a deleted website, so that its name is free at once. Only
// root can enter it: the files still belong to a user that is gone, and the next user may
// get the same number.
func (a *App) trashDir() string { return filepath.Join(a.cfg.WebRoot, ".hostq-deleted") }

// throwAway moves a folder there. Where that is not possible, such as a disk of its own,
// it deletes the files right away.
func (a *App) throwAway(folder string) error {
	if _, err := os.Lstat(folder); os.IsNotExist(err) {
		return nil
	}
	dir := a.trashDir()
	err := os.MkdirAll(dir, 0700)
	if err == nil {
		err = os.Chmod(dir, 0700)
	}
	if err == nil && os.Rename(folder, filepath.Join(dir, randomToken()[:16])) == nil {
		return nil
	}
	return os.RemoveAll(folder)
}

var trashMu sync.Mutex

// emptyTrash deletes what is there. The caller does not hold lockConfig.
func (a *App) emptyTrash() error {
	trashMu.Lock()
	defer trashMu.Unlock()
	dir := a.trashDir()
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return nil
	}
	return os.RemoveAll(dir)
}

// emptyTrashSoon waits a little, so that a mistake is seen, but nobody has to wait for a
// website with a million files. What is left when hostQ stops goes at its next start.
func (a *App) emptyTrashSoon(wait time.Duration) error {
	result := make(chan error, 1)
	go func() {
		err := a.emptyTrash()
		if err != nil {
			log.Printf("files of deleted websites: %v", err)
		}
		result <- err
	}()
	select {
	case err := <-result:
		return err
	case <-time.After(wait):
		return nil
	}
}
