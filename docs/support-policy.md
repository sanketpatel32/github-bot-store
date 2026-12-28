# Support policy

The current source and the most recent tagged release are the supported installation paths. Tagged binaries do not include later source changes. For the latest checks, event handling and state fixes, use the source in the [setup download](deploying-bots.md).

## Builds and verification

- Bots use the Go standard library. The Go toolchain version matters for security updates. Use a patched Go release that satisfies the version in [go.mod](../go.mod), currently 1.25 or later. CI uses the Go 1.26 series.
- The [release workflow](../.github/workflows/release.yml) creates Linux archives, checksums and signature assets. Follow [release verification](verifying-releases.md) to check the archive and signing identity.
- CI runs formatting, vet, race tests, builds, local behavior checks, the permission matrix, the report tests and `govulncheck`. A clean scan covers the vulnerabilities known to that tool when it ran.
- Before upgrading, keep a copy of state files and review any pending webhook deliveries. Restart the process to reload configuration. Verify a dry run and the [deployment settings](deploying-bots.md) before enabling writes.
