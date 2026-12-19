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

## Pull requests

- Work in a fork and open pull requests against `main`. `main` accepts changes only through pull requests.
- Use Conventional Commits for titles (`fix:`, `feat:`, `docs:`, `chore:`), as DDEV does.
- When bringing in a pull request from FiloSottile/mkcert, keep its original author on the commits (fetch `refs/pull/<number>/head` from upstream) and link the upstream pull request in the description.
- Add tests for changes in behavior.
