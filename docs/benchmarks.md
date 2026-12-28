# Local resource measurements

Measured on 27 December 2026 using Go 1.26.12 on Linux amd64 under WSL, with `GOMAXPROCS=2`. Results vary with architecture, load and the Go toolchain.

| Measurement | Result |
| --- | ---: |
| Mean stripped executable size across 30 bots | 6.84 MiB |
| Idle PR size labeler RSS one second after startup | 6.76 MiB |
| Shared gateway RSS after the first successful health check | 9.31 MiB |
| Two child processes, sum of reported RSS | 14.78 MiB |

The two children were `pr-size-labeler` and `conventional-pr-check`. Summing RSS can count shared pages more than once. These figures describe startup and idle memory. They do not estimate peak use under deliveries or during a large sweep.

## Reproduce

From the project root, run `sh ./bench.sh`. It builds all bots with `CGO_ENABLED=0` and `-ldflags="-s -w"`, counts actual file sizes and measures one loopback webhook process on Linux. Set `BENCH_PORT` if port 18999 is occupied.

For the [two-bot gateway](../bots-runner/README.md), start the documented configuration, wait for a successful `GET /healthz`, and inspect `VmRSS` in `/proc/<pid>/status` for the supervisor and its two children. Both children exited when the gateway received SIGTERM in the local check.

Run `go test -run '^$' -bench Gateway -benchmem ./bots-runner` to measure routing allocations with a mock HTTP transport. That benchmark excludes the memory used by downstream processes.
