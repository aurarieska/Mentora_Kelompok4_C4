package main

import (
	"fmt"
	"os"

	"mentora/helper"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] == "" {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/hashpw <password>")
		os.Exit(2)
	}

	hash, err := helper.HashPassword(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Println(hash)
}
