package main

import (
	"fmt"
	"os"

	"github.com/usegavel/gavel/tools/contextmap"
)

func main() {
	result := contextmap.Run(os.Args[1:])
	if _, err := os.Stdout.WriteString(result.Out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprint(os.Stderr, result.Err)
	os.Exit(result.Code)
}
