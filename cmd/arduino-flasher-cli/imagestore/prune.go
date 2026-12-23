// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package imagestore

import (
	"os"

	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"

	"github.com/arduino/arduino-flasher-cli/cmd/feedback"
	"github.com/arduino/arduino-flasher-cli/cmd/i18n"
)

func newPruneCmd() *cobra.Command {
	var all, forceYes bool
	cmd := &cobra.Command{
		Use:   "prune",
		Short: "Remove partial downloads and other files the flasher left",
		Long: `Remove everything in the image store except the stored images: partial
downloads, images that a flash did not keep, and temporary directories that a
crash left. With --all, remove the stored images too. Run it when no flash is
running.
`,
		Example: " " + os.Args[0] + " store prune\n" +
			" " + os.Args[0] + " store prune --all\n",
		Args: cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			imageStore := openStore()
			if all && !forceYes {
				stored, err := imageStore.Stored()
				if err != nil {
					feedback.Fatal(err.Error(), feedback.ErrGeneric)
				}
				if len(stored) > 0 && !confirmRemove(stored) {
					return
				}
			}
			freed, err := imageStore.Prune(all)
			if err != nil {
				feedback.Fatal(i18n.Tr("error pruning the image store: %v", err), feedback.ErrGeneric)
			}
			feedback.PrintResult(pruneResult{Directory: imageStore.Root(), Freed: freed})
		},
	}
	cmd.Flags().BoolVarP(&all, "all", "a", false, "Remove the stored images too")
	cmd.Flags().BoolVarP(&forceYes, "yes", "y", false, "Remove the stored images without asking")
	return cmd
}

type pruneResult struct {
	Directory string `json:"directory"`
	Freed     int64  `json:"freed"`
}

func (r pruneResult) Data() interface{} {
	return r
}

func (r pruneResult) String() string {
	return i18n.Tr("Image store pruned: %s\nFreed: %s", r.Directory, humanize.IBytes(uint64(r.Freed))) //nolint:gosec
}
