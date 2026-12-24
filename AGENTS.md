# Working on ddev/mkcert

This is DDEV's public fork of FiloSottile/mkcert. Read the top of `README.md` for its purpose and status, and [ddev/ddev#7460](https://github.com/ddev/ddev/issues/7460) for the plan.

## Compatibility

Existing mkcert installations must keep working. Don't change these without an explicit decision in an issue:

- How the CA directory is found (`$CAROOT`, then the per-OS default) and the file names in it (`rootCA.pem`, `rootCA-key.pem`).
- The CA's subject, and its name in the trust stores (`mkcert development CA <serial>`).
- Command-line flags, their behavior, and the names of the files mkcert writes.

## Code

- Keep the upstream copyright header in existing files. New files use the same header.
- Code for one operating system lives in files with an OS suffix (`truststore_windows.go`). Check every platform after changing code:

  ```bash
  for os in linux darwin windows; do GOOS=$os go build ./... && GOOS=$os staticcheck ./...; done
  go test -race ./...
  ```

- `go vet` reports "possible misuse of unsafe.Pointer" in `truststore_windows.go`. That's an existing false positive in the Windows API calls; don't work around it in unrelated changes.

## Tests

The tests build the `mkcert` binary and run it, so they describe its behavior however the code behind it changes. Each run uses its own `CAROOT` and `TRUST_STORES=none`, so it doesn't touch this machine's trust stores.

`compat_test.go` compares this fork with upstream mkcert v1.4.4: usage text, `-CAROOT`, a CA shared between the two, and the files and certificate fields each writes for the same arguments. Run it with an upstream binary:

```bash
GOBIN=~/tmp/mkcert-upstream go install filippo.io/mkcert@v1.4.4
MKCERT_UPSTREAM_BIN=~/tmp/mkcert-upstream/mkcert go test -race ./...
```

`TestCompatInstall` installs a CA with one tool and uninstalls it with the other. It changes the machine's trust stores and may ask for `sudo`, so it runs only with `MKCERT_TEST_INSTALL=1`. `MKCERT_TEST_STORES` picks the stores, `system` by default. CI runs it on Linux with `system,nss`. `install_test.go` holds the other tests that need `MKCERT_TEST_INSTALL=1`, such as NSS database locations, which use a temporary `HOME`.

A failing compatibility test means a change in behavior that existing users would notice. Fix the change, or decide on it in an issue first.

## Releasing

Releases are cut by a maintainer. `.github/workflows/release.yml` does the rest: it builds with GoReleaser Pro, signs, publishes and packages. Its header comment describes each job.

### Cut a release

1. Start it in the Actions tab: Release, Run workflow, on `main`, with the new tag, such as `v1.4.8`. Pushing a tag does the same. A tag with a suffix, such as `v1.4.8-rc1`, makes a prerelease.
2. Wait for all four jobs. The last step publishes the release, so there is no draft to publish by hand.
3. Edit the release's generated notes. Immutable releases still allow that.
4. In ddev/ddev, bump `ARG MKCERT_VERSION` in `containers/ddev-webserver/Dockerfile`. The `Makefile` reads the version from that line.

To test a release change, release an `-rc` tag first. A prerelease publishes no Homebrew formula and no AUR package.

### What a release publishes

- **Release assets:** `mkcert-<tag>-<os>-<arch>[.exe]` for 10 targets, and `SHA256SUMS`. DDEV and others download them by URL, so these names must stay the same; the `GoReleaser snapshot` CI job checks them with `.github/workflows/check-release-assets.sh`.
- **Signatures and attestation:** macOS binaries are signed with the DDEV Foundation's Developer ID and notarized, and Windows binaries carry its Authenticode signature. Every binary has a build provenance attestation.
- **Packages:** the `ddev-mkcert` formula in `ddev/homebrew-ddev`, and the `ddev-mkcert-bin` AUR package. Both are published only for full releases.

### Configuration

- `.goreleaser.yml` compiles, and `.goreleaser/release.yml` releases the binaries the build job compiled and the signing jobs signed. Both include `.goreleaser/common.yml`, which holds everything else. All three need GoReleaser Pro. Snapshots run without a license key:

  ```bash
  goreleaser release --snapshot --clean
  ./.github/workflows/layout-binaries.sh dist ~/tmp/prebuilt
  PREBUILT_DIR=~/tmp/prebuilt goreleaser release --snapshot --clean --config .goreleaser/release.yml
  ./.github/workflows/check-release-assets.sh dist
  ```

- **Secrets:** the `PUSH_SERVICE_ACCOUNT_TOKEN` and `DDEV_SIGNING_SERVICE_ACCOUNT_TOKEN` repository secrets, which reach the same 1Password items as ddev/ddev's release. They hold the GoReleaser Pro key, the AUR key, the Homebrew tap token, and the Apple signing and notarization credentials.
- **Windows signing:** a self-hosted runner with the `windows-signer` label holds the code-signing token. Its job runs no repository code: keep it that way.

### When a release fails

- **Before the GoReleaser step,** a failure leaves only the tag.
- **After it,** the draft release exists, and for a full release the Homebrew formula and the AUR package already point at its downloads, which 404 until the release is published. Fix the cause, then publish the draft, or retry.
- **To retry with the same tag,** delete the draft release, if any, and the tag, then run the workflow again. A tag with no published release isn't protected by immutable releases.
- **A published release can't be changed.** Its tag and assets are immutable, so fix forward with a new tag.

## Pull requests

- Work in a fork and open pull requests against `main`. `main` accepts changes only through pull requests.
- Use Conventional Commits for titles (`fix:`, `feat:`, `docs:`, `chore:`), as DDEV does.
- When bringing in a pull request from FiloSottile/mkcert, keep its original author on the commits (fetch `refs/pull/<number>/head` from upstream) and link the upstream pull request in the description.
- Add tests for changes in behavior.
