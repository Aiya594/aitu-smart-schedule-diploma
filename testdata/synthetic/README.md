# Synthetic data sets

Input for the solver, made with seed 1. The name gives the number of streams and the target room load in percent. `streams-100-load-35.json` is the demo set, the others are for experiments.

To create a file again:

```sh
go run ./cmd/datagen -streams 100 -load 35 -seed 1 -out testdata/synthetic/streams-100-load-35.json
```

Rooms are whole, so the real load can be lower than the target, most of all in small sets. The command prints the real load.

Groups, disciplines, room numbers and lesson times follow a real trimester. Teachers are numbers. Group sizes, capacities, availability and preferences are invented.
