package docsdata

import _ "embed"

//go:embed docs_index.json
var DocsIndexJSON []byte

//go:embed search_index.json
var SearchIndexJSON []byte

//go:embed nav_order.yml
var NavOrderYAML []byte
