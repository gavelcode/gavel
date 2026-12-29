package yamldocument

import (
	"errors"
	"fmt"
	"io"

	"gopkg.in/yaml.v3"
)

var ErrMoreThanOne = errors.New("the file holds a second YAML document, which is not read: put everything in the first one")

func RefuseMore(decoder *yaml.Decoder) error {
	for {
		var next yaml.Node
		err := decoder.Decode(&next)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read what follows the first YAML document: %w", err)
		}
		if !isEmpty(next) {
			return ErrMoreThanOne
		}
	}
}

func isEmpty(document yaml.Node) bool {
	if document.Kind == yaml.DocumentNode && len(document.Content) == 1 {
		return document.Content[0].Tag == "!!null"
	}
	return document.Kind == 0
}
