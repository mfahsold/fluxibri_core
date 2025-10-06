// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"fmt"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"
)

// Bind decodes the current Viper state into target. When prefix is non-empty
// only keys under that namespace are decoded. Struct fields should use the
// `mapstructure` tag to match environment variable names.
func Bind(prefix string, target any) error {
	if target == nil {
		return fmt.Errorf("config: Bind target must not be nil")
	}

	settings := viper.AllSettings()
	if prefix != "" {
		sub := viper.Sub(prefix)
		if sub == nil {
			return fmt.Errorf("config: prefix %q not found", prefix)
		}
		settings = sub.AllSettings()
	}

	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		TagName:          "mapstructure",
		WeaklyTypedInput: true,
		Result:           target,
	})
	if err != nil {
		return fmt.Errorf("config: create decoder: %w", err)
	}

	if err := decoder.Decode(settings); err != nil {
		return fmt.Errorf("config: decode: %w", err)
	}
	return nil
}
