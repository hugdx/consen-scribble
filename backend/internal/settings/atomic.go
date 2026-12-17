package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// WriteAtomic writes data to path through a temp file in the same directory
// (fsync, then rename), so a crash never leaves a half-written file. Parent
// directories are created with 0755. On Windows chmod errors are ignored.
func WriteAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".consen-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(name)
		}
	}()
	if err := tmp.Chmod(perm); err != nil && runtime.GOOS != "windows" {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// moveAside renames a damaged file to <path>.corrupt-<unix>, or -1, -2, ...
// when that name is taken, and returns the new path.
func moveAside(path string) (string, error) {
	base := fmt.Sprintf("%s.corrupt-%d", path, time.Now().Unix())
	dest := base
	for n := 1; ; n++ {
		_, err := os.Lstat(dest)
		if os.IsNotExist(err) {
			break
		}
		if err != nil {
			return "", err
		}
		dest = fmt.Sprintf("%s-%d", base, n)
		if n > 10000 {
			return "", fmt.Errorf("no free backup name for %s", path)
		}
	}
	if err := os.Rename(path, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func damagedWarning(newPath string) string {
	return "The settings file could not be read and was moved to " + newPath + "; defaults are used."
}
