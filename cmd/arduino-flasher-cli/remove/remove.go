// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package remove

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/arduino/arduino-flasher-cli/cmd/feedback"
	"github.com/arduino/arduino-flasher-cli/cmd/i18n"
	"github.com/arduino/arduino-flasher-cli/internal/registry"
	"github.com/arduino/arduino-flasher-cli/internal/store"
)

// NewRemoveCmd creates the command that removes stored images from the image store.
func NewRemoveCmd() *cobra.Command {
	var osStr, version string
	var all, forceYes bool
	cmd := &cobra.Command{
		Use:   "remove [board]",
		Short: "Remove stored images from the image store",
		Long: `Remove the stored images of a board, or all of them with --all.

--os and --version keep only the images that match, as list shows them. Before
it removes more than one image, remove asks for confirmation.
`,
		Example: " " + os.Args[0] + " remove unoq\n" +
			" " + os.Args[0] + " remove unoq --os debian\n" +
			" " + os.Args[0] + " remove unoq --version 20250915-173\n" +
			" " + os.Args[0] + " remove --all\n",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 || all == (len(args) == 1) {
				return errors.New(i18n.Tr("give a board, or --all"))
			}
			return nil
		},
		Run: func(cmd *cobra.Command, args []string) {
			imageStore, err := store.Default()
			if err != nil {
				feedback.Fatal(i18n.Tr("error opening the image store: %v", err), feedback.ErrGeneric)
			}
			stored, err := imageStore.Stored()
			if err != nil {
				feedback.Fatal(err.Error(), feedback.ErrGeneric)
			}
			names := stored
			if !all {
				board, ok := registry.BoardByID(args[0])
				if !ok {
					feedback.Fatal(i18n.Tr("%s is not a board, use one of: %s", args[0], strings.Join(registry.BoardIDs(), ", ")), feedback.ErrBadArgument)
				}
				releases, err := registry.NewClient().Fetch(cmd.Context())
				if err != nil {
					feedback.Warning(err.Error())
				}
				names = []string{}
				for _, r := range releases.Filter(osStr, board.ID) {
					if (version == "" || r.Version == version) && slices.Contains(stored, r.FileName) {
						names = append(names, r.FileName)
					}
				}
			}
			if len(names) > 1 && !forceYes {
				feedback.Printf("%s\n  %s\n", i18n.Tr("These stored images will be removed:"), strings.Join(names, "\n  "))
				feedback.Print(i18n.Tr("Do you want to remove %d images? (yes/no)", len(names)))
				var yesInput string
				if _, err := fmt.Scanf("%s\n", &yesInput); err != nil {
					feedback.Fatal(err.Error(), feedback.ErrBadArgument)
				}
				if yes := strings.ToLower(yesInput); yes != "yes" && yes != "y" {
					return
				}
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
	cmd.Flags().BoolVarP(&all, "all", "a", false, "Remove all stored images")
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
