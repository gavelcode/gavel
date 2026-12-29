package catalog

import (
	_ "embed"
	"fmt"
)

//go:embed catalog.yaml
var embeddedCatalog []byte

var loaded *Catalog

func active() *Catalog {
	if loaded == nil {
		catalog, err := ParseCatalog(embeddedCatalog)
		if err != nil {
			panic(fmt.Sprintf("catalog: %v", err))
		}
		loaded = catalog
	}
	return loaded
}

func SetCatalog(catalog *Catalog) {
	loaded = catalog
}
