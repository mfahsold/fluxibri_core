package main

import "testing"

func BenchmarkLoadContent(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, _, _, err := loadContent("../../docs_index.json", "../../docs/nav_order.yml"); err != nil {
			b.Fatal(err)
		}
	}
}
