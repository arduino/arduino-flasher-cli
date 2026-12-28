// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package flash

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/arduino/go-paths-helper"
	runas "github.com/arduino/go-windows-runas"
	"github.com/dustin/go-humanize"
	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"github.com/arduino/arduino-flasher-cli/cmd/arduino-flasher-cli/drivers"
	"github.com/arduino/arduino-flasher-cli/cmd/arduino-flasher-cli/interactive"
	"github.com/arduino/arduino-flasher-cli/cmd/argparse"
	"github.com/arduino/arduino-flasher-cli/cmd/feedback"
	"github.com/arduino/arduino-flasher-cli/cmd/i18n"
	"github.com/arduino/arduino-flasher-cli/internal/registry"
	"github.com/arduino/arduino-flasher-cli/internal/types/serial"
	"github.com/arduino/arduino-flasher-cli/internal/updater"
)

func NewFlashCmd() *cobra.Command {
	var forceYes, preserveUser, keepImage bool
	var serialStr string
	var tempDir string
	var rootSizeStr string
	var osStr string
	var version string
	appCmd := &cobra.Command{
		Use:   "flash [board] [image]",
		Short: "Flash a Linux image on the board",
		Long: `Flash a Linux image on the board.

WARNING: This operation will completely replace the current system on the board.
Make sure to backup any important data before proceeding.

The first argument is the board to flash, the second an OS image file already on disk.
Both arguments are optional. If no arguments are specified, the interactive wizard is
started.

If a board is specified without an OS image file:
  - The online manifest is read and a stored image is reused after checksum verification
  - Without --keep, a new download is removed after a successful flash; a failed
    flash keeps it, so a retry does not download it again
  - Unless a --version is specified, the most recent OS image will be selected
  - If more than one distribution is available, it may be specified with --os

NOTE: On Windows, required drivers are automatically installed with elevated privileges.
`,
		Example: " " + os.Args[0] + " flash\n" +
			" " + os.Args[0] + " flash unoq\n" +
			" " + os.Args[0] + " flash unoq --keep\n" +
			" " + os.Args[0] + " flash unoq --version 20250915-173\n" +
			" " + os.Args[0] + " flash unoq ./my-image.tar.zst\n" +
			" " + os.Args[0] + " flash unoq /path/to/debian-image.tar.zst \n" +
			" " + os.Args[0] + " flash unoq /path/to/arduino-unoq-debian-image-20250915-173 \n" +
			" " + os.Args[0] + " flash unoq --temp-dir /path/to/custom/tempDir \n" +
			" " + os.Args[0] + " flash unoq --preserve-user \n" +
			" " + os.Args[0] + " flash unoq --root-size 12GB \n",

		Args: cobra.MaximumNArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			checkDriversInstalled()
			if serialStr != "" {
				s, err := serial.Parse(serialStr)
				if err != nil {
					feedback.Fatal(i18n.Tr("invalid --serial value %q: must be a decimal integer (e.g. 123456789) or a hexadecimal integer (e.g. 0x1A2B3C4D). Prefix with 0x to force hexadecimal for digit-only values", serialStr), feedback.ErrBadArgument)
				}
				// The updater and daemon RPC consume the serial as a decimal integer
				// (see issue #96). Normalize the CLI input to decimal here.
				serialStr = s.Decimal()
			}
			// Flashing needs a board, and the wizard is what asks for one.
			if len(args) == 0 {
				interactive.Run(cmd.Context(), keepImage)
				return
			}
			imageArg := ""
			if len(args) > 1 {
				imageArg = args[1]
			}

			rootSize := uint64(0)
			if rootSizeStr != "" {
				if preserveUser {
					feedback.Fatal(i18n.Tr("cannot specify root-size when preserve-user is enabled"), feedback.ErrBadArgument)
				}

				var err error
				rootSize, err = humanize.ParseBytes(rootSizeStr)
				if err != nil {
					feedback.Fatal(i18n.Tr("invalid root-size value: %v", err), feedback.ErrBadArgument)
				}

				if rootSize < updater.MinRootSize {
					feedback.Fatal(i18n.Tr("root-size must be at least %s", humanize.IBytes(updater.MinRootSize)), feedback.ErrBadArgument)
				}
			}

			runFlashCommand(cmd.Context(), args[0], imageArg, osStr, version, serialStr, forceYes, preserveUser, tempDir, rootSize, keepImage)
		},
	}
	appCmd.Flags().StringVarP(&version, "version", "v", "", "Version of the image to download. Leave empty for latest")
	appCmd.Flags().StringVar(&osStr, "os", "", "Distribution to download, if more than one is available")
	appCmd.Flags().StringVarP(&serialStr, "serial", "s", "", "Serial number of the board as a decimal integer (e.g., 123456789) or a hexadecimal integer (e.g., 0x1A2B3C4D). Digit-only values are treated as decimal; prefix with 0x to force hexadecimal")
	appCmd.Flags().BoolVarP(&forceYes, "yes", "y", false, "Automatically confirm all prompts")
	appCmd.Flags().StringVar(&tempDir, "temp-dir", "", "Path to the directory in which the image will be downloaded and extracted, without the image store")
	appCmd.Flags().BoolVar(&keepImage, "keep", false, "Keep a new download in the image store. A stored image is always kept")
	appCmd.Flags().BoolVar(&preserveUser, "preserve-user", false, "Preserve user partition")
	appCmd.Flags().StringVar(&rootSizeStr, "root-size", "", "Size of the root partition (e.g. 10GB). Leave empty for autodetection")
	appCmd.MarkFlagsMutuallyExclusive("keep", "temp-dir")

	return appCmd
}

func checkDriversInstalled() {
	if runtime.GOOS != "windows" {
		return
	}

	// If the process is already elevated there is no need for a UAC round-trip:
	// install the drivers in-process so the output is shown directly.
	if admin, _ := runas.IsAdminProcess(); admin {
		err := drivers.InstallDrivers("")
		if errors.Is(err, drivers.ErrRebootRequired) {
			rebootRequiredFatal()
		}
		if err != nil {
			feedback.Fatal(i18n.Tr("error installing drivers: %v", err), feedback.ErrGeneric)
		}
		return
	}

	exe, err := os.Executable()
	if err != nil {
		feedback.Fatal(i18n.Tr("error installing drivers: %v", err), feedback.ErrGeneric)
	}
	pwd, _ := os.Getwd()

	// The elevated child runs with a hidden console, so its stdout/stderr are
	// lost. Have it mirror its output to a log file we can read back and show.
	logFile, err := paths.MkTempFile(nil, "arduino-flasher-drivers-*.log")
	if err != nil {
		feedback.Fatal(i18n.Tr("error installing drivers: %v", err), feedback.ErrGeneric)
	}
	logPath := logFile.Name()
	logFile.Close()
	defer os.Remove(logPath)

	exitCode, err := runas.RunElevated(exe, pwd, []string{"install-drivers", "--log-file", `"` + logPath + `"`}, true)
	if err != nil {
		feedback.Fatal(i18n.Tr("error installing drivers: %v", err), feedback.ErrGeneric)
	}

	// Surface whatever the hidden elevated child logged.
	printDriverLog(logPath)

	if exitCode == drivers.RebootRequiredExitCode {
		rebootRequiredFatal()
	}

	if exitCode != 0 {
		feedback.Fatal(i18n.Tr("driver installation failed (exit code %d)", exitCode), feedback.ErrGeneric)
	}
}

// printDriverLog prints the content the elevated child mirrored to logPath, if any.
func printDriverLog(logPath string) {
	if data, readErr := os.ReadFile(logPath); readErr == nil && len(data) > 0 {
		feedback.Print(string(data))
	}
}

func rebootRequiredFatal() {
	feedback.Fatal(i18n.Tr("A system reboot is required to finalize the driver installation. Please reboot your computer and run the flash command again."), feedback.ErrGeneric)
}

func runFlashCommand(ctx context.Context, boardID, imageArg string, imageOs string, version, serialStr string, forceYes bool, preserveUser bool, tempDir string, rootSize uint64, keepImage bool) {
	boardID, imageArg, version = argparse.LegacyArgs(boardID, imageArg, version)

	board, ok := registry.BoardByID(boardID)
	if !ok {
		feedback.Fatal(i18n.Tr("%s is not a board, use one of: %s", boardID, strings.Join(registry.BoardIDs(), ", ")), feedback.ErrBadArgument)
	}
	imagePath, err := resolveImage(imageArg)
	if err != nil {
		feedback.Fatal(err.Error(), feedback.ErrBadArgument)
	}
	if imagePath != nil && keepImage {
		feedback.Fatal(i18n.Tr("--keep works only for a downloaded image"), feedback.ErrBadArgument)
	}

	// Resolved before the prompt, so a board with no published image fails while
	// the board is still intact, the prompt can name the version, and the
	// download does not have to look the index up again.
	var rel registry.Release
	target := ""
	if imagePath != nil {
		target = imagePath.Base()
	} else {
		releases, err := registry.NewClient().Fetch(ctx)
		if err != nil {
			// May be the index holding the image, which the lookup below finds out.
			feedback.Warning(err.Error())
		}
		imageOs = cmp.Or(imageOs, board.DefaultOs)
		if rel, err = releases.Resolve(imageOs, board.ID, version); err != nil {
			feedback.Fatal(i18n.Tr("error looking up the image: %v", err), feedback.ErrBadArgument)
		}
		target = i18n.Tr("%s %s for the %s", imageOs, rel.Version, board.Label)
	}

	if !forceYes && !preserveUser {
		feedback.Warning("\n" + color.RedString(i18n.Tr("flashing a new Linux image will erase any existing data that you have on the board.")))
		feedback.Printf("Do you want to proceed and flash %s on the board? (yes/no)", target)

		var yesInput string
		_, err := fmt.Scanf("%s\n", &yesInput)
		if err != nil {
			feedback.Fatal(err.Error(), feedback.ErrBadArgument)
		}
		yes := strings.ToLower(yesInput) == "yes" || strings.ToLower(yesInput) == "y"

		if !yes {
			return
		}
	}

	opts := updater.FlashOptions{
		Serial:       serialStr,
		PreserveUser: preserveUser,
		TempDir:      tempDir,
		RootSize:     rootSize,
		Keep:         keepImage,
	}
	if imagePath != nil {
		err = updater.FlashImage(ctx, imagePath, board.ID, opts)
	} else {
		err = updater.DownloadAndFlash(ctx, board.ID, rel, opts)
	}
	if err != nil {
		feedback.Fatal(i18n.Tr("error flashing the board: %v", err), feedback.ErrBadArgument)
	}
	feedback.Print("\nThe board has been successfully flashed. You can now power-cycle the board (unplug and re-plug). Remember to remove the jumper.")
}

// resolveImage returns the path of the image the argument points at, or nil when
// there is no argument, which is what asks for one to be downloaded.
func resolveImage(arg string) (*paths.Path, error) {
	if arg == "" {
		return nil, nil
	}
	imagePath, err := paths.New(arg).Abs()
	if err != nil {
		return nil, fmt.Errorf("could not find image absolute path: %v", err)
	}
	if !imagePath.Exist() {
		return nil, fmt.Errorf("there is no image at %s", arg)
	}
	return imagePath, nil
}
