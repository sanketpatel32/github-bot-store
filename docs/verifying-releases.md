# Verify a release download

The [release workflow](../.github/workflows/release.yml) publishes checksums and detached Cosign signatures for its bot archives. Download the archive and verification files from the same [release tag](https://github.com/sanketpatel32/repo-triage/releases).

## Check the archive

```sh
tag=v0.1.0
archive=stale-bot-linux-amd64.tar.gz
gh release download "$tag" --repo sanketpatel32/repo-triage \
  --pattern "$archive" --pattern checksums.txt
sha256sum --check --ignore-missing checksums.txt
```

Check that the output names your chosen archive and reports `OK` before extracting it.

## Check who signed it

With a Cosign version that supports detached certificate and signature files, continue in the same directory. The `v0.1.0` assets encode both files in base64. [Sigstore verification guide](https://docs.sigstore.dev/cosign/verifying/verify/)

```sh
gh release download "$tag" --repo sanketpatel32/repo-triage \
  --pattern "$archive.sig" --pattern "$archive.pem"
base64 -d "$archive.sig" > "$archive.signature"
base64 -d "$archive.pem" > "$archive.certificate"
# The signed identity is permanent, even after a repository rename.
case "$tag" in
  v0.1.0|v0.1.1) signer=sanketpatel32/github-bot-store ;;
  *) signer=sanketpatel32/repo-triage ;;
esac
identity="https://github.com/$signer/.github/workflows/release.yml@refs/tags/$tag"
cosign verify-blob "$archive" \
  --signature "$archive.signature" \
  --certificate "$archive.certificate" \
  --certificate-identity "$identity" \
  --certificate-oidc-issuer "https://token.actions.githubusercontent.com"
```
