// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Remove removes the stored archive with the given file name.
func (s *Store) Remove(name string) error {
	path := filepath.Join(s.Dir(), name)
	info, err := os.Lstat(path)
	if err != nil || filepath.Base(name) != name || !isStored(fs.FileInfoToDirEntry(info)) {
		return fmt.Errorf("%s is not a stored image", name)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("could not remove the stored image %s: %w", name, err)
	}
	return nil
}

// Prune removes everything in the store except the stored archives, or everything
// with all, and returns the freed bytes.
func (s *Store) Prune(all bool) (int64, error) {
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("could not list the image store: %w", err)
	}
	var others []string
	for _, entry := range entries {
		if path := filepath.Join(s.root, entry.Name()); all || path != s.Dir() {
			others = append(others, path)
		}
	}
	images, err := os.ReadDir(s.Dir())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("could not list the image store: %w", err)
	}
	for _, image := range images {
		if !isStored(image) {
			others = append(others, filepath.Join(s.Dir(), image.Name()))
		}
	}
	var freed int64
	for _, other := range others {
		freed += dirSize(other)
		if err := os.RemoveAll(other); err != nil {
			return freed, fmt.Errorf("could not remove %s: %w", other, err)
		}
	}
	return freed, nil
}

// dirSize returns the bytes of the regular files in path. It skips what it cannot read.
func dirSize(path string) int64 {
	var size int64
	_ = filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			if info, err := entry.Info(); err == nil {
				size += info.Size()
			}
		}
		return nil
	})
	return size
}

func isStored(entry fs.DirEntry) bool {
	return entry.Type().IsRegular() && !strings.HasPrefix(entry.Name(), ".")
}
