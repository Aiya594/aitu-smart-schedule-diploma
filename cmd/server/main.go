// Command server runs the scheduling platform in API or worker mode.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: server <api|worker>")
	}
	flag.Parse()
	mode := flag.Arg(0)
	if flag.NArg() != 1 || (mode != "api" && mode != "worker") {
		flag.Usage()
		os.Exit(2)
	}
	fmt.Fprintf(os.Stderr, "server: %s mode is not implemented yet\n", mode)
	os.Exit(1)
}
