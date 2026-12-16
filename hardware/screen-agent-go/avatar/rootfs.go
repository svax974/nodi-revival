package avatar

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

// ErrUnsafeEntry marks an installed-pack entry that is neither a regular file
// nor a real directory: a symbolic link, a device, a FIFO or a socket. The
// directory is shared with the control API, so nothing in it is trusted.
var ErrUnsafeEntry = errors.New("not a regular file or directory (symbolic link, device or FIFO)")

// regularFS is the read-only view of the shared avatar directory used to load
// an installed pack. It is confined to the directory with os.Root (a path
// cannot leave it, whatever symbolic links it holds) and it only serves real
// directories and regular files: every path component is Lstat'ed first, so a
// symlinked pack directory, a symlinked avatar.json or a FIFO named avatar.json
// is refused before anything is opened (opening a FIFO would block the
// agent's main loop).
type regularFS struct{ root *os.Root }

// check Lstats every component of name and returns the info of the last one,
// which must be a regular file or a directory; its parents must be directories.
func (f regularFS) check(op, name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	var (
		info   fs.FileInfo
		err    error
		prefix string
	)
	parts := strings.Split(name, "/")
	for i, part := range parts {
		prefix = path.Join(prefix, part)
		if info, err = f.root.Lstat(prefix); err != nil {
			return nil, err
		}
		last := i == len(parts)-1
		switch mode := info.Mode(); {
		case mode.IsDir():
		case mode.IsRegular() && last:
		default:
			return nil, &fs.PathError{Op: op, Path: name, Err: ErrUnsafeEntry}
		}
	}
	return info, nil
}

// Open implements fs.FS. The opened file is checked again against the entry
// that was Lstat'ed, so one swapped in between is refused.
func (f regularFS) Open(name string) (fs.File, error) {
	before, err := f.check("open", name)
	if err != nil {
		return nil, err
	}
	file, err := f.root.Open(name)
	if err != nil {
		return nil, err
	}
	after, err := file.Stat()
	if err != nil || !os.SameFile(before, after) || !(after.Mode().IsRegular() || after.IsDir()) {
		file.Close()
		return nil, &fs.PathError{Op: "open", Path: name, Err: ErrUnsafeEntry}
	}
	return file, nil
}

// Stat implements fs.StatFS without following a final symbolic link.
func (f regularFS) Stat(name string) (fs.FileInfo, error) { return f.check("stat", name) }

// ReadDir implements fs.ReadDirFS, refusing a directory that holds anything
// but regular files and directories.
func (f regularFS) ReadDir(name string) ([]fs.DirEntry, error) {
	dir, err := f.Open(name)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	lister, ok := dir.(fs.ReadDirFile)
	if !ok {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
	}
	entries, err := lister.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() && !entry.IsDir() {
			return nil, &fs.PathError{Op: "readdir", Path: path.Join(name, entry.Name()), Err: ErrUnsafeEntry}
		}
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, nil
}

// openInstalled confines reads to avatarDir. The caller closes the root.
func openInstalled(avatarDir string) (*os.Root, error) {
	if _, err := os.Stat(avatarDir); err != nil {
		return nil, fmt.Errorf("avatarDir: %w", err)
	}
	return os.OpenRoot(avatarDir)
}
