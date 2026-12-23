// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package imagestore

import (
	"fmt"
	"os"
	"strings"

	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"

	"github.com/arduino/arduino-flasher-cli/cmd/feedback"
	"github.com/arduino/arduino-flasher-cli/cmd/i18n"
	"github.com/arduino/arduino-flasher-cli/internal/store"
)

// NewStoreCmd creates the command that shows the image store and manages its contents.
func NewStoreCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "store",
		Short: "Show and manage the image store",
		Long: `Show where the image store is and how much space it uses.

The subcommands list the stored images and remove them.
`,
		Example: " " + os.Args[0] + " store\n" +
			" " + os.Args[0] + " store list\n",
		Args: cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			imageStore := openStore()
			stored, err := imageStore.Stored()
			if err != nil {
				feedback.Fatal(err.Error(), feedback.ErrGeneric)
			}
			feedback.PrintResult(storeResult{Directory: imageStore.Root(), Images: len(stored), Used: imageStore.Size()})
		},
	}
	cmd.AddCommand(newListCmd(), newRemoveCmd(), newPruneCmd())
	return cmd
}

type storeResult struct {
	Directory string `json:"directory"`
	Images    int    `json:"images"`
	Used      int64  `json:"used"`
}

func (r storeResult) Data() interface{} {
	return r
}

func (r storeResult) String() string {
	return i18n.Tr("Image store: %s\nStored images: %d\nUsed space: %s", r.Directory, r.Images, humanize.IBytes(uint64(r.Used))) //nolint:gosec
}

func openStore() *store.Store {
	imageStore, err := store.Default()
	if err != nil {
		feedback.Fatal(i18n.Tr("error opening the image store: %v", err), feedback.ErrGeneric)
	}
	return imageStore
}

// confirmRemove lists names and asks whether to remove them. It returns true when the user agrees.
func confirmRemove(names []string) bool {
	feedback.Printf("%s\n  %s\n", i18n.Tr("These stored images will be removed:"), strings.Join(names, "\n  "))
	feedback.Print(i18n.Tr("Do you want to remove %d images? (yes/no)", len(names)))
	var yesInput string
	if _, err := fmt.Scanf("%s\n", &yesInput); err != nil {
		feedback.Fatal(err.Error(), feedback.ErrBadArgument)
	}
	yes := strings.ToLower(yesInput)
	return yes == "yes" || yes == "y"
}
