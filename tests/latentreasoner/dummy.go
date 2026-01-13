// SPDX-FileCopyrightText: 2026 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package latentreasoner provides lightweight integration harnesses used by the
// latentreasoner test-suite. It intentionally contains at least one non-build-tagged
// file so repository tooling (vet/lint) can analyze the package in standard CI runs.
package latentreasoner





// dummy prevents the package from being excluded by build constraints in default tooling runs. Keep a no-op reference to avoid "unused" linter errors.
var _ = 0