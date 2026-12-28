// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package imagestore

import (
	"os"
	"path/filepath"

	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/spf13/cobra"

	"github.com/arduino/arduino-flasher-cli/cmd/feedback"
	"github.com/arduino/arduino-flasher-cli/cmd/i18n"
	"github.com/arduino/arduino-flasher-cli/internal/registry"
	"github.com/arduino/arduino-flasher-cli/internal/tablestyle"
)

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the stored images",
		Long: `List the stored images with their board, distribution, version and size.

The board, distribution and version come from the published indexes. They are
empty for an image that no index lists.
`,
		Example: " " + os.Args[0] + " store list\n",
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			imageStore := openStore()
			stored, err := imageStore.Stored()
			if err != nil {
				feedback.Fatal(err.Error(), feedback.ErrGeneric)
			}
			var releases registry.Releases
			if len(stored) > 0 {
				if releases, err = registry.NewClient().Fetch(cmd.Context()); err != nil {
					feedback.Warning(err.Error())
				}
			}
			result := storeListResult{Images: []storedImage{}}
			for _, name := range stored {
				image := storedImage{FileName: name}
				if info, err := os.Stat(filepath.Join(imageStore.Dir(), name)); err == nil {
					image.Size = info.Size()
				}
				for _, r := range releases {
					if r.FileName == name {
						image.Board, image.Os, image.Version = r.Board, r.OS, r.Version
						break
					}
				}
				result.Images = append(result.Images, image)
			}
			feedback.PrintResult(result)
		},
	}
}

type storedImage struct {
	FileName string `json:"file_name"`
	Board    string `json:"board,omitempty"`
	Os       string `json:"os,omitempty"`
	Version  string `json:"version,omitempty"`
	Size     int64  `json:"size"`
}

type storeListResult struct {
	Images []storedImage `json:"images"`
}

func (r storeListResult) Data() interface{} {
	return r
}

func (r storeListResult) String() string {
	if len(r.Images) == 0 {
		return i18n.Tr("No stored images.")
	}
	t := table.NewWriter()
	t.SetStyle(tablestyle.CustomCleanStyle)
	t.AppendHeader(table.Row{"BOARD", "OS", "VERSION", "SIZE", "FILE"})
	t.SetColumnConfigs([]table.ColumnConfig{
		{Name: "BOARD", Align: text.AlignLeft},
		{Name: "OS", Align: text.AlignLeft},
		{Name: "VERSION", Align: text.AlignLeft},
		{Name: "SIZE", Align: text.AlignRight},
		{Name: "FILE", Align: text.AlignLeft},
	})
	for _, image := range r.Images {
		t.AppendRow(table.Row{image.Board, image.Os, image.Version, humanize.IBytes(uint64(image.Size)), image.FileName}) //nolint:gosec
	}
	return t.Render()
}
