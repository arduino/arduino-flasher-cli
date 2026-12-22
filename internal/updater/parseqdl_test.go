// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseQdlLogLine(t *testing.T) {
	tests := []struct {
		line string
		want QDLLogLine
	}{
		{
			line: "Waiting for EDL device...",
			want: QDLLogLine{
				Op:  Waiting,
				Log: "Waiting for EDL device...",
			},
		},
		{
			line: "waiting for programmer...",
			want: QDLLogLine{
				Op:  Waiting,
				Log: "waiting for programmer...",
			},
		},
		{
			line: `flashed "xbl_a" successfully`,
			want: QDLLogLine{
				Op:  Flashed,
				Log: `flashed "xbl_a" successfully`,
			},
		},
		{
			line: `flashed "rootfs" successfully at 65058kB/s`,
			want: QDLLogLine{
				Op:  Flashed,
				Log: `flashed "rootfs" successfully at 65058kB/s`,
			},
		},
		{
			line: `flashed "rootfs" successfully (9.1 GiB, 28.1 MiB/s)`,
			want: QDLLogLine{
				Op:  Flashed,
				Log: `flashed "rootfs" successfully (9.1 GiB, 28.1 MiB/s)`,
			},
		},
		{
			line: "flashed 38 partitions (9.6 GiB written in 5 min 54 s, 27.9 MiB/s), applied 13 patches",
			want: QDLLogLine{
				Op:  Unknown,
				Log: "flashed 38 partitions (9.6 GiB written in 5 min 54 s, 27.9 MiB/s), applied 13 patches",
			},
		},
		{

			line: "13 patches applied",
			want: QDLLogLine{
				Op:  Unknown,
				Log: "13 patches applied",
			},
		},
		{
			line: "partition 0 is now bootable",
			want: QDLLogLine{
				Op:  Unknown,
				Log: "partition 0 is now bootable",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			result := parseQdlLogLine(tt.line)
			require.Equal(t, tt.want, result)
		})
	}
}
