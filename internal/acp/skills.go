package acp

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Move the whole bundle out of discovery, keeping relative assets and links intact.
func (l *ResourceList) scanSkills(root string) error {
	for _, dir := range []string{root, root + ".ravin-disabled"} {
		if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if path == dir {
				return nil
			}
			if strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			name := d.Name()
			if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
				file, e := os.Stat(filepath.Join(path, "SKILL.md"))
				if e != nil || !file.Mode().IsRegular() {
					return nil
				}
			} else if filepath.Dir(path) == dir && strings.HasSuffix(name, ".md") && d.Type().IsRegular() {
				name = strings.TrimSuffix(name, ".md")
			} else {
				return nil
			}
			info, e := d.Info()
			if e != nil {
				return e
			}
			rel, e := filepath.Rel(dir, path)
			if e != nil {
				return e
			}
			other := root
			if dir == root {
				other += ".ravin-disabled"
			}
			l.Items = append(l.Items, Resource{Name: name, Detail: filepath.Base(filepath.Dir(root)) + "/skills", Path: path, Enabled: dir == root, Shared: root != l.Target, marker: filepath.Join(other, rel), info: info})
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (r Resource) changeSkill(remove bool, trash func(string) error) error {
	info, err := os.Lstat(r.Path)
	if err != nil {
		return err
	}
	if r.info == nil || !os.SameFile(info, r.info) {
		return errors.New("Skill changed. Refresh before editing.")
	}
	if remove {
		return trash(r.Path)
	}
	if _, err := os.Lstat(r.marker); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("Cannot move skill to %s; check for conflicts", r.marker)
	}
	if err := os.MkdirAll(filepath.Dir(r.marker), 0700); err != nil {
		return err
	}
	return os.Rename(r.Path, r.marker)
}

func (l ResourceList) installSkill(name, body string) error {
	header, _, ok := strings.Cut(strings.ReplaceAll(body, "\r\n", "\n"), "\n---\n")
	if !ok || !strings.HasPrefix(header, "---\n") || !strings.Contains(header, "\nname:") || !strings.Contains(header, "\ndescription:") {
		return errors.New("Include SKILL.md frontmatter with name and description")
	}
	if err := os.MkdirAll(l.Target, 0700); err != nil {
		return err
	}
	dir := filepath.Join(l.Target, name)
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	file := filepath.Join(dir, "SKILL.md")
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		os.Remove(dir)
		return err
	}
	_, err = f.WriteString(body)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(file)
		os.Remove(dir)
	}
	return err
}
