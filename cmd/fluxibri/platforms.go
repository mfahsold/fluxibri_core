// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import builderpkg "github.com/mfahsold/fluxibri_core/pkg/builder"

func hostStackPlatform() string {
	return builderpkg.HostPlatform()
}

func normalizeStackPlatforms(in string) string {
	return builderpkg.NormalizePlatforms(in)
}
