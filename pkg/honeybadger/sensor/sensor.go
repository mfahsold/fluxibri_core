// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package sensor

import (
	"github.com/mindprince/gonvml"
)

// PowerDevice wraps gonvml.Device for power readings.
type PowerDevice struct {
	dev gonvml.Device
}

// NewPowerDevice initialises NVML and returns a device by index.
func NewPowerDevice(index int) (*PowerDevice, error) {
	if err := gonvml.Initialize(); err != nil {
		return nil, err
	}
	dev, err := gonvml.DeviceHandleByIndex(uint(index))
	if err != nil {
		return nil, err
	}
	return &PowerDevice{dev: dev}, nil
}

// Watts queries the current power usage in watts.
func (p *PowerDevice) Watts() (float64, error) {
	power, err := p.dev.PowerUsage()
	if err != nil {
		return 0, err
	}
	return float64(power) / 1000, nil
}
