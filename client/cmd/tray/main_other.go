//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("clouddrive-tray is supported on Windows only")
}
