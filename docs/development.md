# Development

```sh
make test      # go test -race -shuffle=on, in parallel across all cores
make check     # format, vet, lint, vulncheck, tests — as in CI
make fuzz      # fuzz targets in parallel, 10 s each
make coverage  # coverage.html
```

`make` runs the commands inside the Go container (no host installation required) and uses all available cores. Two switches speed up tests without changing normal application behaviour: `PHYSIOBASE_TEST_NO_DELAY=1` disables artificial delays after failed sign-ins, and `PHYSIOBASE_BCRYPT_COST=4` lowers bcrypt cost (production remains 12). The test suite sets both itself. The same commands can be run manually:

```sh
go test -race -shuffle=on -count=1 -parallel 8 ./...
golangci-lint run ./...
gofumpt -l -extra .
```

The same checks, plus `go mod tidy` and `govulncheck`, run in CI on every push
(see [`.hearthforge-ci.toml`](../.hearthforge-ci.toml)). On every push to
`master`, CI also builds the container image and publishes it to
`forge.gpl-nas.de/physiobase:latest`; tagged releases publish both the versioned
image and `:latest` after the image scan passes.
