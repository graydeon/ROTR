// rotr-opt retimes bus routes to cut transfer waits without adding vehicles.
package main

import (
	"fmt"
	"os"
)

func main() {
	const usage = "usage: rotr-opt blocks|run|trips|hold|rules [flags]    (flags of one command: rotr-opt run -h)"
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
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
	case "-h", "-help", "--help", "help":
		fmt.Println(usage)
	default:
		fmt.Fprintln(os.Stderr, "rotr-opt: unknown command", os.Args[1])
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "rotr-opt:", err)
		os.Exit(1)
	}
}
