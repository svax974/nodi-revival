package avatar

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

// packFS copies the bundled pole_position pack into an in-memory filesystem
// under directory id, after letting edit change its files (name → content).
func packFS(t *testing.T, id string, edit func(files map[string]string)) fs.FS {
	t.Helper()
	files := map[string]string{}
	root := "packs/" + DefaultID
	err := fs.WalkDir(bundled, root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := fs.ReadFile(bundled, name)
		files[strings.TrimPrefix(name, root+"/")] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(files)
	}
	out := fstest.MapFS{}
	for name, content := range files {
		out[id+"/"+name] = &fstest.MapFile{Data: []byte(content)}
	}
	return out
}

// replaceIn substitutes the first occurrence of old in a pack file.
func replaceIn(t *testing.T, files map[string]string, file, old, replacement string) {
	t.Helper()
	if !strings.Contains(files[file], old) {
		t.Fatalf("%s does not contain %q", file, old)
	}
	files[file] = strings.Replace(files[file], old, replacement, 1)
}

// customPack builds a pack from a manifest and extra part files.
func customPack(id, manifestJSON string, parts map[string]string) fs.FS {
	out := fstest.MapFS{id + "/avatar.json": &fstest.MapFile{Data: []byte(manifestJSON)}}
	for name, content := range parts {
		out[id+"/"+name] = &fstest.MapFile{Data: []byte(content)}
	}
	return out
}

func mustLoad(t *testing.T, fsys fs.FS, id string) *Pack {
	t.Helper()
	pack, err := Load(fsys, id)
	if err != nil {
		t.Fatal(err)
	}
	return pack
}
