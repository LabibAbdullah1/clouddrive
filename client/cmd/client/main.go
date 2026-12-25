package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Println("clouddrive-client scaffold (M0) — sync engine implemented in M2")
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println("0.1.0-m0")
	}
}
