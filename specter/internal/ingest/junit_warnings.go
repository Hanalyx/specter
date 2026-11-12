package ingest

import "github.com/Hanalyx/specter/internal/annotation"

// JUnitDuplicateSuffixDrops selects dropped names with Go-only name evidence.
// Callers supply only actual JUnit drops, in traversal order. C-21.
func JUnitDuplicateSuffixDrops(dropped []string) []string {
	var eligible []string
	for _, name := range dropped {
		if len(annotation.Name(name).Pairs) == 0 && len(annotation.GoName(name).Pairs) > 0 {
			eligible = append(eligible, name)
		}
	}
	return eligible
}
