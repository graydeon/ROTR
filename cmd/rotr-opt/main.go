// rotr-opt retimes bus routes to cut transfer waits without adding vehicles.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: rotr-opt blocks|run|trips|hold|rules [flags]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "blocks":
		blocks(os.Args[2:])
	case "run":
		run(os.Args[2:])
	case "trips":
		trips(os.Args[2:])
	case "hold":
		hold(os.Args[2:])
	case "rules":
		rules(os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, "rotr-opt: unknown command", os.Args[1])
		os.Exit(2)
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "rotr-opt:", err)
		os.Exit(1)
	}
}
