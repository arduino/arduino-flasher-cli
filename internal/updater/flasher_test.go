// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"encoding/xml"
	"slices"
	"testing"

	"github.com/arduino/go-paths-helper"
	"github.com/stretchr/testify/require"
)

func TestCreateNoUserProgram(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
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
			want: []string{"rootfs", "PrimaryGPT"},
		},
		{
			name: "single line",
			in:   `<data><program label="rootfs"/><program label='userdata'></program><program label="PrimaryGPT"/></data>`,
			want: []string{"rootfs", "PrimaryGPT"},
		},
		{
			name: "without userdata",
			in:   `<data><program label="rootfs"/><program label="PrimaryGPT"/></data>`,
			want: []string{"rootfs", "PrimaryGPT"},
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
			var data struct {
				Programs []struct {
					Label string `xml:"label,attr"`
				} `xml:"program"`
			}
			require.NoError(t, xml.Unmarshal(got, &data))
			labels := make([]string, 0, len(data.Programs))
			for _, p := range data.Programs {
				labels = append(labels, p.Label)
			}
			require.Equal(t, tt.want, labels)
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
