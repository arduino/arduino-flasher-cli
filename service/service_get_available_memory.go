// This file is part of arduino-flasher-cli.
//
// SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
// SPDX-License-Identifier: GPL-3.0-or-later

package service

import (
	"context"
	"os"
	"path/filepath"

	"github.com/shirou/gopsutil/v4/disk"

	"github.com/arduino/arduino-flasher-cli/internal/store"
	flasher "github.com/arduino/arduino-flasher-cli/rpc/cc/arduino/flasher/v1"
)

func (s *flasherServerImpl) GetAvailableFreeSpace(ctx context.Context, req *flasher.GetAvailableFreeSpaceRequest) (*flasher.GetAvailableFreeSpaceResponse, error) {
	imageStore, err := store.Default()
	if err != nil {
		return nil, err
	}
	root := filepath.Dir(imageStore.Dir())
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, err
	}
	dk, err := disk.Usage(root)
	if err != nil {
		return nil, err
	}

	return &flasher.GetAvailableFreeSpaceResponse{
		FreeSpace: dk.Free,
	}, nil
}
