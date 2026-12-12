// Command check-module-archive checks that the module's files make a valid
// module zip, which is what go get downloads.
package main

import (
	"fmt"
	"os"

	"golang.org/x/mod/zip"
)

func main() {
	if _, err := zip.CheckDir("../.."); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Module archive is valid")
}
