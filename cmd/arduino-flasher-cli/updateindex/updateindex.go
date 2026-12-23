// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package updateindex

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/arduino/arduino-flasher-cli/cmd/feedback"
	"github.com/arduino/arduino-flasher-cli/cmd/i18n"
	"github.com/arduino/arduino-flasher-cli/internal/registry"
)

// NewUpdateIndexCmd creates the command that downloads the image indexes again.
func NewUpdateIndexCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "update-index",
		Short: "Download the latest image indexes",
		Long: `Download the image indexes and save them. The other commands download the
indexes when the saved ones are older than one hour.`,
		Example: " " + os.Args[0] + " update-index\n",
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			if _, err := registry.NewClient().Update(cmd.Context()); err != nil {
				feedback.Fatal(i18n.Tr("error updating the image indexes: %v", err), feedback.ErrGeneric)
			}
			feedback.PrintResult(updateIndexResult{})
		},
	}
}

type updateIndexResult struct{}

func (r updateIndexResult) Data() interface{} {
	return r
}

func (r updateIndexResult) String() string {
	return i18n.Tr("Image indexes updated")
}
