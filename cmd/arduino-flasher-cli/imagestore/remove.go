// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package imagestore

import (
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/arduino/arduino-flasher-cli/cmd/feedback"
	"github.com/arduino/arduino-flasher-cli/cmd/i18n"
	"github.com/arduino/arduino-flasher-cli/internal/registry"
)

func newRemoveCmd() *cobra.Command {
	var osStr, version string
	var forceYes bool
	cmd := &cobra.Command{
		Use:   "remove board",
		Short: "Remove stored images from the image store",
		Long: `Remove the stored images of a board.

--os and --version keep only the images that match, as store list shows them.
Before it removes more than one image, remove asks for confirmation. To remove
all the stored images, use store prune --all.
`,
		Example: " " + os.Args[0] + " store remove unoq\n" +
			" " + os.Args[0] + " store remove unoq --os debian\n" +
			" " + os.Args[0] + " store remove unoq --version 20250915-173\n",
		Args: cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			imageStore := openStore()
			stored, err := imageStore.Stored()
			if err != nil {
				feedback.Fatal(err.Error(), feedback.ErrGeneric)
			}
			board, ok := registry.BoardByID(args[0])
			if !ok {
				feedback.Fatal(i18n.Tr("%s is not a board, use one of: %s", args[0], strings.Join(registry.BoardIDs(), ", ")), feedback.ErrBadArgument)
			}
			releases, err := registry.NewClient().Fetch(cmd.Context())
			if err != nil {
				feedback.Warning(err.Error())
			}
			names := []string{}
			for _, r := range releases.Filter(osStr, board.ID) {
				if (version == "" || r.Version == version) && slices.Contains(stored, r.FileName) {
					names = append(names, r.FileName)
				}
			}
			if len(names) > 1 && !forceYes && !confirmRemove(names) {
				return
			}
			for _, name := range names {
				if err := imageStore.Remove(name); err != nil {
					feedback.Fatal(i18n.Tr("error removing the image: %v", err), feedback.ErrBadArgument)
				}
			}
			feedback.PrintResult(removeResult{Removed: names})
		},
	}
	cmd.Flags().StringVarP(&version, "version", "v", "", "Remove only the image with this version")
	cmd.Flags().StringVar(&osStr, "os", "", "Remove only the images of this distribution")
	cmd.Flags().BoolVarP(&forceYes, "yes", "y", false, "Remove more than one image without asking")
	return cmd
}

type removeResult struct {
	Removed []string `json:"removed"`
}

func (r removeResult) Data() interface{} {
	return r
}

func (r removeResult) String() string {
	if len(r.Removed) == 0 {
		return i18n.Tr("No stored images to remove.")
	}
	return i18n.Tr("Removed images:") + "\n  " + strings.Join(r.Removed, "\n  ")
}
