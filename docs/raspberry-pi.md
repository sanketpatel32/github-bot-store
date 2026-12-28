# Run a bot on an ARM board

Use a 64-bit Linux distribution for the published ARM64 builds. Check `uname -m` on the board. The [release installer](package-managers.md) selects the architecture and verifies the checksum before extracting the binary.

For the current source, unzip a **Local Go build** from the [library](index.html#gallery) and follow the [self-hosting guide](deploying-bots.md#self-host). You can cross-compile from another machine if memory on the board is tight.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o stale-bot-arm64 ./bots/stale-bot
```

For a 32-bit ARMv7 system, use `GOARCH=arm GOARM=7`. Copy the executable to the board. Keep credentials in secret files and store timer state on a persistent writable volume. Start with `DRY_RUN=true`. For stale cleanup, `CLOSE_AFTER_DAYS=0` enables warnings only.

Use a process manager such as [systemd](../deploy/systemd-example.service). Check the service's actual memory use after a representative sweep. The [benchmark results](benchmarks.md) were measured on amd64. For webhook bots bind to loopback, forward HTTPS via a reverse proxy and keep the delivery spool private.
