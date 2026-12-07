// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"slices"
	"testing"

	"github.com/arduino/go-paths-helper"
	"github.com/stretchr/testify/require"
)

func TestCreateNoUserProgram(t *testing.T) {
	noUser := `<?xml version="1.0" ?>
<data>
  <program filename="../disk-sdcard.img.root" label="rootfs"/>
  <program filename="gpt_main0.bin" label="PrimaryGPT"/>
</data>
`
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "with userdata",
			in: `<?xml version="1.0" ?>
<data>
  <program filename="../disk-sdcard.img.root" label="rootfs"/>
  <program filename="../disk-sdcard.img.home" label="userdata"/>
  <program filename="gpt_main0.bin" label="PrimaryGPT"/>
</data>
`,
			want: noUser,
		},
		{
			name: "without userdata",
			in:   noUser,
			want: noUser,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := paths.New(t.TempDir())
			src, dst := dir.Join("rawprogram0.xml"), dir.Join("rawprogram0.nouser.xml")
			require.NoError(t, src.WriteFile([]byte(tt.in)))

			require.NoError(t, createNoUserProgram(src, dst))

			got, err := dst.ReadFile()
			require.NoError(t, err)
			require.Equal(t, tt.want, string(got))
		})
	}
}

func TestAppendBoardSerial(t *testing.T) {
	base := []string{"qdl", "--storage", "emmc"}

	t.Run("Empty serial leaves args untouched", func(t *testing.T) {
		args, err := appendBoardSerial(base, "")
		require.NoError(t, err)
		require.Equal(t, base, args)
	})

	t.Run("Decimal serial is appended as hex", func(t *testing.T) {
		args, err := appendBoardSerial(base, "305419896")
		require.NoError(t, err)
		require.Equal(t, append(slices.Clone(base), "--serial", "12345678"), args)
	})

	t.Run("Invalid serial returns an error", func(t *testing.T) {
		args, err := appendBoardSerial(base, "not-a-serial")
		require.Error(t, err)
		require.Nil(t, args)
	})
}
