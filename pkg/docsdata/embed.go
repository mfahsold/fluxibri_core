// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package docsdata

import _ "embed"

//go:embed docs_index.json
var DocsIndexJSON []byte

//go:embed search_index.json
var SearchIndexJSON []byte

//go:embed nav_order.yml
var NavOrderYAML []byte
