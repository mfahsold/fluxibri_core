package docsdata

import "testing"

func TestEmbeddedAssetsPresent(t *testing.T) {
    if len(DocsIndexJSON) == 0 {
        t.Fatalf("DocsIndexJSON is empty (embed broken)")
    }
    if len(SearchIndexJSON) == 0 {
        t.Fatalf("SearchIndexJSON is empty (embed broken)")
    }
    if len(NavOrderYAML) == 0 {
        t.Fatalf("NavOrderYAML is empty (embed broken)")
    }
}

