// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later
//lint:file-ignore U1000 Pending shared memory optimisation hooks will reuse this helper

//go:build linux

package voice

import (
	"os"

	"golang.org/x/sys/unix"
)

func makeMemFile(name string) (*os.File, error) {
	fd, err := unix.MemfdCreate(name, unix.MFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}
