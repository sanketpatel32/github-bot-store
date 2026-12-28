# Install a released bot

Release downloads contain Linux amd64 and arm64 binaries. Find your bot on the [releases page](https://github.com/sanketpatel32/repo-triage/releases). Use the catalog's source build when the release has no archive for your bot or platform.

## Install on Linux

From a local checkout, run the installer with the bot name and target directory. This example installs without elevated privileges.

```sh
mkdir -p "$HOME/.local/bin"
sh ./install.sh stale-bot "$HOME/.local/bin"
"$HOME/.local/bin/stale-bot" version
```

The installer selects the matching architecture and checks the archive against the release checksum before extracting it. Set `REPO_TRIAGE_VERSION=v0.1.1` to install a specific release. By default, it uses the latest release. Set the bot's configuration using the [deployment guide](deploying-bots.md) and run its `doctor` command before starting it.

## Manual verification

Download the matching archive and checksum from one release, then follow the [verification guide](verifying-releases.md).

## Homebrew formula templates

The release workflow provides `homebrew-<bot>.rb` templates for Linux amd64. Maintainers can use them in their own tap.
