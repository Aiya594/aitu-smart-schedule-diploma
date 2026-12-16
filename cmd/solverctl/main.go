// Command solverctl runs timetable experiments outside the server.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	flag.Usage = func() {
		_, _ = fmt.Fprintln(flag.CommandLine.Output(), "Usage: solverctl solve [options]")
	}
	flag.Parse()
	if flag.Arg(0) != "solve" {
		flag.Usage()
		os.Exit(2)
	}
	fmt.Fprintln(os.Stderr, "solverctl: solve is not implemented yet")
	os.Exit(1)
}
