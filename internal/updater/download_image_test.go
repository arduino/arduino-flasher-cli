// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"archive/tar"
	"archive/zip"
	"testing"

	"github.com/arduino/go-paths-helper"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
)

var testImageFiles = []struct{ name, data string }{
	{"image/disk-sdcard.img2", "rootfs"},
	{"image/flash/rawprogram0.xml", "<data/>"},
}

func TestExtractImageTarZst(t *testing.T) {
	tmp := paths.New(t.TempDir())
	archivePath := tmp.Join("image.tar.zst")
	f, err := archivePath.Create()
	require.NoError(t, err)
	zw, err := zstd.NewWriter(f)
	require.NoError(t, err)
	tw := tar.NewWriter(zw)
	for _, e := range testImageFiles {
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: e.name, Mode: 0644, Size: int64(len(e.data))}))
		_, err := tw.Write([]byte(e.data))
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	dest := tmp.Join("extracted")
	archive, err := ExtractImage(t.Context(), archivePath, dest, func(string) {})
	require.NoError(t, err)
	require.NotNil(t, archive)
	require.Equal(t, "image/flash", archive.FlashDir)
	require.True(t, archive.Path.IsAbs())
	require.FileExists(t, dest.Join("image", "flash", "rawprogram0.xml").String())
	require.NoFileExists(t, dest.Join("image", "disk-sdcard.img2").String())

	size, err := archive.FileSize("../disk-sdcard.img2")
	require.NoError(t, err)
	require.Equal(t, int64(len("rootfs")), size)
	_, err = archive.FileSize("../missing.img")
	require.Error(t, err)
}

func TestExtractImageZip(t *testing.T) {
	tmp := paths.New(t.TempDir())
	archivePath := tmp.Join("image.zip")
	f, err := archivePath.Create()
	require.NoError(t, err)
	zw := zip.NewWriter(f)
	for _, e := range testImageFiles {
		w, err := zw.Create(e.name)
		require.NoError(t, err)
		_, err = w.Write([]byte(e.data))
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	// qdl cannot read a zip: it is extracted whole.
	dest := tmp.Join("extracted")
	archive, err := ExtractImage(t.Context(), archivePath, dest, func(string) {})
	require.NoError(t, err)
	require.Nil(t, archive)
	require.FileExists(t, dest.Join("image", "flash", "rawprogram0.xml").String())
	require.FileExists(t, dest.Join("image", "disk-sdcard.img2").String())
}
