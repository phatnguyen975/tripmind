package evaluation

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

var errInsideData = errors.New("--out must be outside the data folder")

// ReserveOutput creates the new output directory of one invocation. The
// creation is atomic, so two invocations never share a target.
func ReserveOutput(out, dataDir string) error {
	out = filepath.Clean(out)
	data, err := os.Stat(dataDir)
	if err != nil {
		return errors.New("--out cannot be checked against the data folder")
	}
	if info, err := os.Stat(out); err == nil && os.SameFile(info, data) {
		return errInsideData
	}
	// Directories are compared as files, so links and letter case cannot hide
	// that the target is below the data folder.
	var child fs.FileInfo
	for dir := filepath.Dir(out); ; dir += string(filepath.Separator) + ".." {
		info, err := os.Stat(dir)
		if err != nil {
			return errors.New("--out needs an existing parent directory")
		}
		if os.SameFile(info, data) {
			return errInsideData
		}
		// The root is its own parent.
		if child != nil && os.SameFile(info, child) {
			break
		}
		child = info
	}
	if err := os.Mkdir(out, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return errors.New("--out must not exist")
		}
		return errors.New("--out cannot be created")
	}
	return nil
}
