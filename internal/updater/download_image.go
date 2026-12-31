// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path"

	"github.com/arduino/go-paths-helper"
	"github.com/codeclysm/extract/v4"
	"github.com/klauspost/compress/zstd"
	"github.com/schollz/progressbar/v3"

	"github.com/arduino/arduino-flasher-cli/cmd/feedback"
	"github.com/arduino/arduino-flasher-cli/cmd/i18n"
	"github.com/arduino/arduino-flasher-cli/internal/registry"
)

// DownloadConfirmCB is a function that is called when a Debian image is ready to be downloaded.
type DownloadConfirmCB func(target string) (bool, error)

func DownloadAndExtract(ctx context.Context, rel registry.Release, temp *paths.Path) error {
	tmpZip, err := DownloadImage(ctx, rel, temp)
	if err != nil {
		return fmt.Errorf("error downloading the image: %v", err)
	}

	if err := ExtractImage(ctx, tmpZip, temp, feedback.Print); err != nil {
		return fmt.Errorf("error extracting the image: %v", err)
	}
	return nil
}

// DownloadImage fetches a release that was already found in an index, and
// returns the archive holding it.
func DownloadImage(ctx context.Context, rel registry.Release, downloadPath *paths.Path) (*paths.Path, error) {
	client := registry.NewClient()

	var bar *progressbar.ProgressBar
	callback := func(current, total int64) {
		if bar == nil {
			bar = progressbar.DefaultBytes(
				total,
				i18n.Tr("Downloading image version %s", rel.Version),
			)
		}
		_ = bar.Set64(current)
	}
	tmpZip, err := client.DownloadFile(ctx, downloadPath, rel, callback)
	if err != nil {
		return nil, fmt.Errorf("could not download the image: %w", err)
	}
	return tmpZip, nil
}

func ExtractImage(ctx context.Context, archive, temp *paths.Path, cb func(string)) error {
	tmpZipFile, err := archive.Open()
	if err != nil {
		return fmt.Errorf("could not open archive: %w", err)
	}
	defer tmpZipFile.Close()

	cb(i18n.Tr("Unzipping image"))
	if err := extract.Archive(ctx, tmpZipFile, temp.String(), func(s string) string {
		cb(s)
		return s
	}); err != nil {
		return fmt.Errorf("could not extract archive: %w", err)
	}
	return nil
}

// ImageArchive is an archive qdl reads the image from: only its flash folder is extracted.
type ImageArchive struct {
	Path     *paths.Path // absolute
	FlashDir string      // path of the flash folder inside the archive
}

// openTar decompresses a plain, gzip or zstd tar archive, the formats qdl
// can read. It returns nil for any other format.
func openTar(r *bufio.Reader) (io.ReadCloser, error) {
	magic, _ := r.Peek(262)
	switch {
	case bytes.HasPrefix(magic, []byte{0x1f, 0x8b}):
		return gzip.NewReader(r)
	case bytes.HasPrefix(magic, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		zr, err := zstd.NewReader(r)
		if err != nil {
			return nil, err
		}
		return zr.IOReadCloser(), nil
	case len(magic) == 262 && string(magic[257:]) == "ustar":
		return io.NopCloser(r), nil
	}
	return nil, nil
}

// FileSize reads the size of a file from the tar headers of the archive. The
// name is relative to the flash folder, as rawprogram0.xml has it.
func (a *ImageArchive) FileSize(name string) (int64, error) {
	f, err := a.Path.Open()
	if err != nil {
		return 0, err
	}
	defer f.Close()
	r, err := openTar(bufio.NewReader(f))
	if err != nil || r == nil {
		return 0, fmt.Errorf("could not read archive %s: %v", a.Path, err)
	}
	defer r.Close()

	name = path.Join(a.FlashDir, name)
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err != nil {
			return 0, fmt.Errorf("could not find %s in %s: %v", name, a.Path, err)
		}
		if path.Clean(hdr.Name) == name {
			return hdr.Size, nil
		}
	}
}

// SetTempDir returns a temporary directory inside the user's cache directory (default).
// The tempDir parameter is used to change the download/extraction directory.
// The caller is responsible for removing the directory when no longer needed.
func SetTempDir(prefix string, tempDir string) (*paths.Path, error) {
	cacheDir := paths.New(tempDir)

	if cacheDir == nil {
		userCacheDir, err := os.UserCacheDir()
		if err != nil {
			return nil, fmt.Errorf("could not get user's cache directory: %w", err)
		}

		cacheDir = paths.New(userCacheDir, "arduino-flasher-cli")
		_ = cacheDir.MkdirAll()
	}

	temp, err := paths.MkTempDir(cacheDir.String(), prefix)
	if err != nil {
		return nil, fmt.Errorf("could not create .cache directory: %w", err)
	}

	return temp, nil
}
