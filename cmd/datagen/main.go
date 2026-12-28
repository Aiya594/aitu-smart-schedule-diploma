// Command datagen creates synthetic data sets for the solver and the database.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"

	"github.com/Aiya594/aitu-smart-schedule-diploma/internal/datagen"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "datagen:", err)
		os.Exit(1)
	}
}

func run() error {
	streams := flag.Int("streams", 100, "number of streams")
	load := flag.Int("load", 35, "target room load in percent")
	seed := flag.Uint64("seed", 1, "random seed; the same seed gives the same data")
	out := flag.String("out", "", "write the solver problem to this JSON file")
	db := flag.Bool("db", false, "fill the database given by the PG* variables")
	reset := flag.Bool("reset", false, "with -db: delete all existing data first")
	flag.Parse()
	if *out == "" && !*db {
		return fmt.Errorf("nothing to do: use -out FILE or -db")
	}

	d, err := datagen.Generate(datagen.Config{Streams: *streams, RoomLoad: *load, Seed: *seed})
	if err != nil {
		return err
	}
	if *out != "" {
		data, err := json.Marshal(d.Problem)
		if err != nil {
			return err
		}
		if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
			return err
		}
	}
	if *db {
		ctx := context.Background()
		conn, err := pgx.Connect(ctx, "")
		if err != nil {
			return err
		}
		defer func() { _ = conn.Close(ctx) }()
		if err := datagen.Seed(ctx, conn, d, *reset); err != nil {
			return err
		}
	}
	fmt.Println(d.Summary())
	return nil
}
