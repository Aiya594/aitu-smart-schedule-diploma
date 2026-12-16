// Command server runs the scheduling platform in API or worker mode.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Aiya594/aitu-smart-schedule-diploma/internal/httpapi"
)

func main() {
	flag.Usage = func() {
		_, _ = fmt.Fprintln(flag.CommandLine.Output(), "Usage: server [api|worker] (default: api)")
	}
	flag.Parse()
	mode := flag.Arg(0)
	if flag.NArg() == 0 {
		mode = "api"
	}
	if flag.NArg() > 1 || (mode != "api" && mode != "worker") {
		flag.Usage()
		os.Exit(2)
	}
	if mode == "worker" {
		log.Fatal("server: worker mode is not implemented yet")
	}
	server := &http.Server{
		Addr:              ":8080",
		Handler:           httpapi.NewRouter(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}
