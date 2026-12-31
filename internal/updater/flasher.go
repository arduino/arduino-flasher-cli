// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/arduino/go-paths-helper"
	"github.com/dustin/go-humanize"
	"github.com/fatih/color"
	"github.com/shirou/gopsutil/v4/disk"

	"github.com/arduino/arduino-flasher-cli/cmd/feedback"
	"github.com/arduino/arduino-flasher-cli/cmd/i18n"
	"github.com/arduino/arduino-flasher-cli/internal/helper"
	"github.com/arduino/arduino-flasher-cli/internal/registry"
	"github.com/arduino/arduino-flasher-cli/internal/types/serial"
	"github.com/arduino/arduino-flasher-cli/internal/updater/artifacts"
)

const (
	GiB               = uint64(1024 * 1024 * 1024)
	DownloadDiskSpace = uint64(4)  // the archive and its flash folder
	ExtractDiskSpace  = uint64(10) // an archive qdl cannot read, extracted whole
	FlashDirDiskSpace = uint64(1)  // the flash folder only
	yesPrompt         = "yes"
)

type FlashOptions struct {
	Serial       string
	PreserveUser bool
	TempDir      string
	RootSize     uint64
}

// DownloadAndFlash fetches the release and flashes it. It is the composition the
// CLI needs; the daemon reports progress between the steps and uses them
// directly instead.
func DownloadAndFlash(ctx context.Context, boardID string, rel registry.Release, opts FlashOptions) error {
	temp, err := SetTempDir("download-", opts.TempDir)
	if err != nil {
		return fmt.Errorf("error creating a temporary directory to extract the archive: %v", err)
	}
	defer func() { _ = temp.RemoveAll() }()

	if err := checkFreeSpace(temp, DownloadDiskSpace, "download and extraction"); err != nil {
		return err
	}

	archive, err := DownloadAndExtract(ctx, rel, temp)
	if err != nil {
		return fmt.Errorf("could not download and extract the image: %v", err)
	}

	return FlashBoard(ctx, opts.Serial, temp, archive, rel.Version, boardID, opts.PreserveUser, opts.RootSize, nil)
}

// FlashImage flashes an image already on disk, extracting it first when it is an
// archive. The image does not say which board it is for, so the caller tells.
func FlashImage(ctx context.Context, imagePath *paths.Path, boardID string, opts FlashOptions) error {
	var archive *ImageArchive
	if !imagePath.IsDir() {
		temp, err := SetTempDir("extract-", opts.TempDir)
		if err != nil {
			return fmt.Errorf("error creating a temporary directory to extract the archive: %v", err)
		}
		defer func() { _ = temp.RemoveAll() }()

		requiredGiB := ExtractDiskSpace
		if canStream(imagePath) {
			requiredGiB = FlashDirDiskSpace
		}
		if err := checkFreeSpace(temp, requiredGiB, "extraction"); err != nil {
			return err
		}

		archive, err = ExtractImage(ctx, imagePath, temp, feedback.Print)
		if err != nil {
			return fmt.Errorf("error extracting the archive: %v", err)
		}
		imagePath = temp
	}

	return FlashBoard(ctx, opts.Serial, imagePath, archive, imagePath.Base(), boardID, opts.PreserveUser, opts.RootSize, nil)
}

func checkFreeSpace(dir *paths.Path, requiredGiB uint64, what string) error {
	d, err := disk.Usage(dir.String())
	if err != nil {
		return err
	}
	if d.Free/GiB < requiredGiB {
		return fmt.Errorf("%s requires up to %d GiB of free space, %s has %s",
			what, requiredGiB, dir, humanize.IBytes(d.Free))
	}
	return nil
}

type FlashEvent struct {
	Log      string
	Progress int
	Total    int
}

type FlashCallback func(FlashEvent)

const (
	// MinRootSize is a floor for a requested root partition. The rootfs shipped
	// in the image is around 7.3 GiB, so anything near that cannot hold it.
	MinRootSize          = 9 * GiB
	MinUserPartitionSize = 2 * GiB
	// SystemReservedBytes is the approximate space taken by Qualcomm system
	// partitions (xbl, abl, boot, tz, ...) before rootfs starts. Used only
	// for the home-partition preview in the wizard; actual sizes are decided
	// by the GPT shipped with the image.
	SystemReservedBytes uint64 = 1 * GiB
)

// FlashBoard flashes the image in downloadedImagePath. When archive is not nil,
// qdl reads from it the files missing there.
func FlashBoard(ctx context.Context, serialStr string, downloadedImagePath *paths.Path, archive *ImageArchive, version string, boardID string, preserveUser bool, rootSize uint64, callback FlashCallback) error {
	qdlPath, cleanup, err := installQdl()
	if err != nil {
		return err
	}
	defer cleanup()

	flashDir, err := searchForFlashDir(downloadedImagePath)
	if err != nil {
		return err
	}

	board, ok := registry.BoardByID(boardID)
	if !ok {
		return fmt.Errorf("unknown board %q", boardID)
	}
	if !board.PreserveUser {
		// Silently ignoring these would wipe data the user asked to keep.
		if preserveUser {
			return fmt.Errorf("preserving the user partition is not supported on the %s", board.Label)
		}
		if rootSize > 0 {
			return fmt.Errorf("choosing the root partition size is not supported on the %s", board.Label)
		}
	}

	rawProgram := "rawprogram0.xml"
	if board.PreserveUser {
		feedback.Print(i18n.Tr("Checking board size and image version. Please connect the board in EDL mode."))
		boardGPT, err := readBoardGPTTable(ctx, qdlPath, flashDir, serialStr)
		if err != nil {
			return err
		}

		boardSize := getBoardSize(boardGPT)
		if rootSize > 0 && rootSize > boardSize-MinUserPartitionSize-SystemReservedBytes {
			return fmt.Errorf("root size exceeds available space. Max size: %d GiB, requested root size: %d GiB", (boardSize-MinUserPartitionSize-SystemReservedBytes)/GiB, rootSize/GiB)
		}
		if rootSize == 0 && !preserveUser {
			// An unknown capacity just means there is no default to apply.
			if variant, err := board.VariantByCapacity(boardSize); err == nil {
				rootSize = variant.DefaultRootSize
			}
		}

		if preserveUser {
			if errT := checkUserPartitionPreservation(boardGPT); errT == nil {
				rawProgram = "rawprogram0.nouser.xml"

				imageTable, err := ParseGptTable(flashDir.Join("gpt_main0.bin"))
				if err != nil {
					return err
				}
				if err := checkUserPartitionPreservation(imageTable); err != nil {
					return fmt.Errorf("it will not be possible to preserve the data: %w", err)
				}
				if !flashDir.Join(rawProgram).Exist() {
					// New images don't ship it.
					if err := createNoUserProgram(flashDir.Join("rawprogram0.xml"), flashDir.Join(rawProgram)); err != nil {
						return err
					}
				}
				// The user data stays where it is on the board, and root takes the space before it.
				userdataStart := boardGPT.UserPartition.FirstLBA
				if userdataStart != imageTable.UserPartition.FirstLBA {
					binCleanup, err := imageTable.MoveUserdata(flashDir.Join("gpt_main0_resized.bin"), userdataStart)
					if err != nil {
						return fmt.Errorf("could not move userdata partition in GPT table: %w", err)
					}
					defer binCleanup()

					rawProgramFile := flashDir.Join(rawProgram)
					rawProgram, cleanup, err = MoveUserdata(rawProgramFile, imageTable.RootPartition.FirstLBA, userdataStart, archive)
					if err != nil {
						return fmt.Errorf("could not move userdata partition in rawprogram0.xml: %w", err)
					}
					defer cleanup()
				}
			} else if callback != nil {
				return fmt.Errorf("it will not be possible to preserve the data: %w", errT)
			} else {
				res, err := func(target string) (bool, error) {
					warnStr := "Linux image " + target + " does not support user partition preservation"
					if errT != nil {
						warnStr = errT.Error()
					}
					feedback.Print(color.RedString("\nWARNING: %s. It will not be possible to preserve your data.\n", warnStr))
					feedback.Printf("Do you want to proceed and flash %s on the board? (yes/no)", target)

					var yesInput string
					_, err := fmt.Scanf("%s\n", &yesInput)
					if err != nil {
						return false, err
					}
					yes := strings.ToLower(yesInput) == yesPrompt || strings.ToLower(yesInput) == "y"
					return yes, nil
				}(version)
				if err != nil {
					return err
				}
				if !res {
					return fmt.Errorf("flashing not confirmed by user, exiting")
				}
			}

		} else if rootSize > 0 {
			gptTableFile := flashDir.Join("gpt_main0.bin")

			table, err := ParseGptTable(gptTableFile)
			if err != nil {
				return fmt.Errorf("could not parse GPT table: %w", err)
			}

			userdataStart := table.RootPartition.FirstLBA + rootSize/512
			binCleanup, err := table.MoveUserdata(flashDir.Join("gpt_main0_resized.bin"), userdataStart)
			if err != nil {
				return fmt.Errorf("could not move userdata partition in GPT table: %w", err)
			}
			defer binCleanup()

			rawProgramFile := flashDir.Join(rawProgram)
			rawProgram, cleanup, err = MoveUserdata(rawProgramFile, table.RootPartition.FirstLBA, userdataStart, archive)
			if err != nil {
				return fmt.Errorf("could not move userdata partition in rawprogram0.xml: %w", err)
			}
			defer cleanup()
		}
		feedback.Print(i18n.Tr("Flashing with qdl [root partition size: %dGiB]", cmp.Or(rootSize, boardGPT.RootPartition.SizeInBytes())/GiB))
	}

	totalPartitions, err := getTotalPartition(flashDir.Join(rawProgram))
	if err != nil {
		return err
	}
	args := []string{qdlPath.String(), "--allow-missing", "--storage", "emmc"}
	if archive != nil {
		// The files on disk come first, so the patched GPT and rawprogram are used.
		args = append(args, "-i", ".", "-i", archive.Path.String()+"::"+archive.FlashDir)
	}
	args, err = appendBoardSerial(append(args, "prog_firehose_ddr.elf", rawProgram, "patch0.xml"), serialStr)
	if err != nil {
		return err
	}

	cmd, err := paths.NewProcess(nil, args...)
	if err != nil {
		return err
	}
	// Setting the directory is needed because rawprogram0.xml contains relative file paths
	cmd.SetDir(flashDir.String())

	if callback != nil {
		progress := 0
		w := helper.NewCallbackWriter(func(line string) {
			parsedLine := parseQdlLogLine(line)
			if parsedLine.Op == Flashed {
				progress++
			}
			callback(FlashEvent{
				Log:      line,
				Progress: progress,
				Total:    totalPartitions,
			})
		})
		cmd.RedirectStderrTo(w)
		cmd.RedirectStdoutTo(w)
	} else {
		stdout, _, err := feedback.DirectStreams()
		if err != nil {
			return err
		}
		cmd.RedirectStderrTo(stdout)
		cmd.RedirectStdoutTo(stdout)
	}

	if err := cmd.RunWithinContext(ctx); err != nil {
		return fmt.Errorf("%w%s", err, qdlExitHint(err))
	}

	return nil
}

// qdlExitHint names the known cause of a qdl failure, when there is one.
func qdlExitHint(err error) string {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && runtime.GOOS == "linux" {
		return "\nPossible qcserial issue? See https://docs.arduino.cc/tutorials/uno-q/update-image/#fixing-qcserial-issue-linux-only for details"
	}
	return ""
}

func searchForFlashDir(extractPath *paths.Path) (*paths.Path, error) {
	pathList, err := extractPath.ReadDirRecursiveFiltered(func(p *paths.Path) bool {
		return p.IsDir()
	}, func(p *paths.Path) bool {
		return p.IsDir() && (p.Base() == "flash" || p.Base() == "flash_UnoQ")
	})
	if err != nil {
		return nil, fmt.Errorf("could not find the `flash` directory: %w", err)
	}
	switch len(pathList) {
	case 1:
		return pathList[0], nil
	case 0:
		return nil, fmt.Errorf("could not find the `flash` directory in: %s", extractPath.String())
	default:
		return nil, fmt.Errorf("multiple `flash` directories found in: %s", extractPath.String())
	}
}

func installQdl() (*paths.Path, func(), error) {
	qdlDir, err := paths.MkTempDir("", "qdl-")
	if err != nil {
		return nil, nil, err
	}

	qdlPath := qdlDir.Join("qdl")
	if runtime.GOOS == "windows" {
		qdlPath = qdlDir.Join("qdl.exe")
	}

	if err = qdlPath.WriteFile(artifacts.QdlBinary); err != nil {
		return nil, nil, err
	}
	if err = qdlPath.Chmod(0755); err != nil {
		return nil, nil, err
	}

	return qdlPath, func() { _ = qdlDir.RemoveAll() }, nil
}

// readBoardGPTTable reads the GPT table of the board performing a qdl read
func readBoardGPTTable(ctx context.Context, qdlPath, flashDir *paths.Path, serialStr string) (GptTable, error) {
	dumpBinPath := flashDir.Join("dump.bin")
	readXMLPath := qdlPath.Parent().Join("read.xml")
	err := readXMLPath.WriteFile(artifacts.ReadXML)
	if err != nil {
		return GptTable{}, err
	}

	// Do not reset the board after reading the GPT, so that the next command (flash) can run immediately.
	args, err := appendBoardSerial([]string{qdlPath.String(), "--skip-reset", "--storage", "emmc", "prog_firehose_ddr.elf", readXMLPath.String()}, serialStr)
	if err != nil {
		return GptTable{}, err
	}
	cmd, err := paths.NewProcess(nil, args...)
	if err != nil {
		return GptTable{}, err
	}
	cmd.SetDir(flashDir.String())
	var out bytes.Buffer
	cmd.RedirectStdoutTo(&out)
	cmd.RedirectStderrTo(&out)
	if err := cmd.RunWithinContext(ctx); err != nil {
		return GptTable{}, fmt.Errorf("could not read the board's partition table: %w%s\n%s", err, qdlExitHint(err), out.String())
	}
	if !dumpBinPath.Exist() {
		return GptTable{}, fmt.Errorf("it was not possible to access the current Debian image GPT table")
	}
	defer func() { _ = dumpBinPath.Remove() }()

	gptTable, err := ParseGptTable(dumpBinPath)
	if err != nil {
		return GptTable{}, fmt.Errorf("could not parse GPT table: %w", err)
	}

	return gptTable, nil
}

// checkUserPartitionPreservation checks the board GPT table and counts the number of partitions, to tell if the board supports preserving the user's data.
func checkUserPartitionPreservation(gpt GptTable) error {
	if gpt.PartitionCount == 73 && gpt.Header.NumPartitions == 76 {
		return fmt.Errorf("the current Debian image (R0) does not support user partition preservation")
	}
	return nil
}

// createNoUserProgram copies src to dst without the userdata program entry.
func createNoUserProgram(src, dst *paths.Path) error {
	data, err := src.ReadFile()
	if err != nil {
		return err
	}
	var out bytes.Buffer
	dec := xml.NewDecoder(bytes.NewReader(data))
	enc := xml.NewEncoder(&out)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if el, ok := tok.(xml.StartElement); ok && el.Name.Local == "program" && slices.ContainsFunc(el.Attr, func(a xml.Attr) bool {
			return a.Name.Local == "label" && a.Value == userdataPartitionName
		}) {
			if err := dec.Skip(); err != nil {
				return err
			}
			continue
		}
		if err := enc.EncodeToken(tok); err != nil {
			return err
		}
	}
	if err := enc.Close(); err != nil {
		return err
	}
	return dst.WriteFile(out.Bytes())
}

func getBoardSize(gpt GptTable) uint64 {
	return (gpt.Header.LastLBA + 1) * 512

}

func appendBoardSerial(args []string, serialStr string) ([]string, error) {
	if serialStr != "" {
		serial, err := serial.FromNum(serialStr)
		if err != nil {
			return nil, err
		}
		args = append(args, "--serial", serial.Hex())
	}
	return args, nil
}
