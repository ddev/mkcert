# mkcert (DDEV fork)

This is a fork of [FiloSottile/mkcert](https://github.com/FiloSottile/mkcert), maintained by the [DDEV](https://github.com/ddev/ddev) project.

## Why this fork exists

DDEV uses mkcert for trusted HTTPS on local development sites: it creates a local certificate authority (CA), installs it in the operating system's and browsers' trust stores, and issues certificates for each project. Upstream mkcert's last release was v1.4.4 in April 2022. Since then, changes in operating systems and browsers have gone unaddressed, for example Chromium's new NSS database location on Linux, and many pull requests and issues remain open.

The DDEV project maintains this fork so that it can:

- Fix trust-store support for current operating systems and browsers.
- Turn mkcert into a Go library that DDEV can call directly, instead of running the `mkcert` binary.
- Review and merge useful pull requests that were submitted upstream, giving credit to their authors.

The plan and its discussion are in [ddev/ddev#7460](https://github.com/ddev/ddev/issues/7460).

## Status

- This repository contains upstream's full history, starting from upstream commit [`1c1dc4e`](https://github.com/FiloSottile/mkcert/commit/1c1dc4ed27ed5936046b6398d39cab4d657a2d8e) (v1.4.4 plus documentation changes).
- **v1.4.5** is this fork's first release. It behaves like upstream v1.4.4, plus the fixes below. Download it from this repository's [releases](https://github.com/ddev/mkcert/releases).
- From v1.4.6 on, releases are published to Homebrew as `ddev/ddev/ddev-mkcert` and to the AUR as `ddev-mkcert-bin`. Chocolatey, Scoop, MacPorts, and Linux distributions' own `mkcert` packages still install upstream mkcert ([ddev/mkcert#11](https://github.com/ddev/mkcert/issues/11)).
- The Go module path is `github.com/ddev/mkcert`.

## Installation

> **Warning**: the `rootCA-key.pem` file that mkcert automatically generates gives complete power to intercept secure requests from your machine. Do not share it.

This fork uses the same CA files as upstream mkcert. If you switch from upstream mkcert, your existing CA and the certificates it issued keep working. Run `mkcert -version` to see which one you have: this fork prints v1.4.5 or later, and upstream prints v1.4.4.

To trust the CA in Firefox, and in Chromium on Linux, mkcert needs `certutil` from NSS: `brew install nss` on macOS, or your Linux distribution's package (`libnss3-tools`, `nss-tools`, `nss`, or `mozilla-nss-tools`).

Start each browser at least once before you run `mkcert -install`, because a browser creates its certificate database on first start. After you install another browser, start it and run `mkcert -install` again.

Some browsers need more than `mkcert -install`:

- **Brave, Opera, and Vivaldi from snap** can include a version of NSS that rejects a CA added by a newer `certutil`. `mkcert -install` prints a note when it finds one of them. If the browser still rejects your certificates, use its deb package instead.
- **LibreWolf on Windows** ignores the Windows certificate store by default. Set `security.enterprise_roots.enabled` to `true` in `about:config`.

### Homebrew (macOS and Linux)

```bash
brew install ddev/ddev/ddev-mkcert
```

`ddev-mkcert` installs the `mkcert` command. If homebrew-core's `mkcert` is installed, `ddev-mkcert` takes over its `mkcert` link, and you can `brew uninstall mkcert` afterwards.

### Arch Linux

Install [`ddev-mkcert-bin`](https://aur.archlinux.org/packages/ddev-mkcert-bin) from the AUR with your AUR helper, for example `yay -S ddev-mkcert-bin`. It provides `mkcert`, so pacman offers to remove Arch's `mkcert` package.

### Release binaries (Linux, FreeBSD, macOS, Windows)

Download the binary for your system from the [releases](https://github.com/ddev/mkcert/releases), then put it on your `PATH` as `mkcert`, or `mkcert.exe` on Windows. For example, on Linux:

```bash
curl -fsSLO https://github.com/ddev/mkcert/releases/download/v1.4.5/mkcert-v1.4.5-linux-amd64
chmod +x mkcert-v1.4.5-linux-amd64
sudo mv mkcert-v1.4.5-linux-amd64 /usr/local/bin/mkcert
```

On FreeBSD, system trust uses `certctl rehash`. Run `mkcert -install` as your normal user, with `sudo` available for the system-store changes. The FreeBSD Firefox package already depends on `nss`, which provides `certutil`.

On Windows, if you run into permission problems, run `mkcert` as an Administrator.

### Building from source

```bash
git clone https://github.com/ddev/mkcert && cd mkcert
go build -ldflags "-X main.Version=$(git describe --tags)"
```

### Verifying a download

Each release includes a `SHA256SUMS` file. Download it next to the binary, then check the binary against it:

```bash
curl -fsSLO https://github.com/ddev/mkcert/releases/download/v1.4.5/mkcert-v1.4.5-linux-amd64
curl -fsSLO https://github.com/ddev/mkcert/releases/download/v1.4.5/SHA256SUMS
sha256sum -c --ignore-missing SHA256SUMS
```

Expect `mkcert-v1.4.5-linux-amd64: OK`. On macOS, use `shasum -a 256 -c --ignore-missing SHA256SUMS`.

Releases after v1.4.6 are code-signed. The macOS binaries are signed with the DDEV Foundation's Developer ID and notarized by Apple, and the Windows binaries carry the DDEV Foundation's Authenticode signature.

Releases after v1.4.6 also have a [build provenance attestation](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations) for each binary. It shows that this repository's release workflow built the binary, and from which commit. Check it with the [GitHub CLI](https://cli.github.com/):

```bash
gh attestation verify mkcert-v1.4.7-linux-amd64 --repo ddev/mkcert
```

## Changes from upstream v1.4.4

Most of these come from pull requests submitted upstream, brought in with their authors' commits. [ddev/mkcert#5](https://github.com/ddev/mkcert/issues/5) lists them and the upstream pull requests still under consideration.

Fixes:

- `-install` finds Chromium's NSS database in `$XDG_DATA_HOME/pki/nssdb` (by default `~/.local/share/pki/nssdb`), where Chromium 146 and later create it on Linux.
- `-install` finds Firefox ESR and Firefox Nightly (Ubuntu's `firefox-trunk`) profiles on Linux.
- `-install` finds the profiles that current Firefox versions create in `$XDG_CONFIG_HOME/mozilla/firefox` (by default `~/.config/mozilla/firefox`) on Linux.
- `-install` finds Chromium, Brave, Opera, and Vivaldi from snap, and Firefox from Flatpak.
- `-install` finds Zen, LibreWolf, Floorp, and Waterfox on Linux, also from Flatpak.
- `-install` lists the NSS databases that have the CA, so you can see if it missed a browser.
- On Linux distributions without `apt`, `yum`, or `zypper`, mkcert says when `certutil` is missing, instead of saying that browsers aren't supported.
- A URL as the first name, such as `mkcert https://example.test/path`, now writes `https___example.test_path.pem` instead of failing.
- With `JAVA_HOME` set but no `cacerts` keystore, mkcert issues certificates instead of stopping with a `keytool` error.
- `keytool` runs with UTF-8 output, so its messages are readable in any language.
- On Windows, `-uninstall` no longer fails when the CA isn't in the system trust store.
- On Windows, `-install` says to run it as administrator when it can't write to Java's trust store.

New:

- FreeBSD support, including release binaries.
- A `linux/riscv64` release binary.

Deliberate differences, which `compat_test.go` checks:

- `-pkcs12` writes the `.p12` file with mode 0600 instead of 0644, because it holds the private key.
- `-csr` works together with `-client`.
- A CA key in PKCS#1 (`BEGIN RSA PRIVATE KEY`) or SEC1 (`BEGIN EC PRIVATE KEY`) format works, not only PKCS#8. This lets mkcert use a CA created by another tool, such as OpenSSL.

## Compatibility

This fork stays compatible with upstream mkcert, so existing installations keep working:

- The same CA location (`$CAROOT`, or mkcert's default directory on each operating system).
- The same file names (`rootCA.pem`, `rootCA-key.pem`).
- The same name for the CA in the trust stores (`mkcert development CA <serial number>`), so either tool can find and remove the other's installation.
- The same command-line flags and behavior, apart from the deliberate differences above.

A CA created by upstream mkcert works with this fork, and the other way around. CI checks this against upstream v1.4.4 on Linux, macOS, and Windows.

## Contributing

This fork is maintained in public, for everyone who uses mkcert, not only DDEV users. Issues and pull requests are welcome here.

- Bug reports and fixes for trust stores on current operating systems and browsers have the highest priority.
- If you opened an issue or pull request upstream that is still relevant, open it here with a link to the upstream one. Upstream pull requests that we merge keep their original author.
- New features are considered when they fit mkcert's purpose: locally trusted certificates for development. Features that serve a different purpose, such as an ACME server, are out of scope.
- CI runs the tests on Linux, macOS, and Windows, compares the results with upstream v1.4.4, and installs and uninstalls the CA in Linux's system and NSS trust stores. Pull requests should include tests where they can; `AGENTS.md` says how to run them.

Problems with HTTPS in DDEV itself belong in [ddev/ddev](https://github.com/ddev/ddev/issues).

## License and credits

mkcert was written by Filippo Valsorda and [the mkcert authors](AUTHORS), and is distributed under the BSD 3-Clause license in [LICENSE](LICENSE). This fork keeps that license and the original copyright notices. Changes made in this fork are under the same license.

---

The rest of this README is upstream's documentation, which still describes this fork's behavior.

## About mkcert

mkcert is a simple tool for making locally-trusted development certificates. It requires no configuration.

```
$ mkcert -install
Created a new local CA 💥
The local CA is now installed in the system trust store! ⚡️
The local CA is now installed in the Firefox trust store (requires browser restart)! 🦊

$ mkcert example.com "*.example.com" example.test localhost 127.0.0.1 ::1

Created a new certificate valid for the following names 📜
 - "example.com"
 - "*.example.com"
 - "example.test"
 - "localhost"
 - "127.0.0.1"
 - "::1"

The certificate is at "./example.com+5.pem" and the key at "./example.com+5-key.pem" ✅
```

<p align="center"><img width="498" alt="Chrome and Firefox screenshot" src="https://user-images.githubusercontent.com/1225294/51066373-96d4aa80-15be-11e9-91e2-f4e44a3a4458.png"></p>

Using certificates from real certificate authorities (CAs) for development can be dangerous or impossible (for hosts like `example.test`, `localhost` or `127.0.0.1`), but self-signed certificates cause trust errors. Managing your own CA is the best solution, but usually involves arcane commands, specialized knowledge and manual steps.

mkcert automatically creates and installs a local CA in the system root store, and generates locally-trusted certificates. mkcert does not automatically configure servers to use the certificates, though, that's up to you.

## Supported root stores

mkcert supports the following root stores:

* macOS system store
* Windows system store
* Linux variants that provide either
    * `update-ca-trust` (Fedora, RHEL, CentOS) or
    * `update-ca-certificates` (Ubuntu, Debian, OpenSUSE, SLES) or
    * `trust` (Arch)
* FreeBSD system store (with `certctl`)
* Firefox (macOS, Linux, and FreeBSD)
* Chrome and Chromium
* Java (when `JAVA_HOME` is set)

To only install the local root CA into a subset of them, you can set the `TRUST_STORES` environment variable to a comma-separated list. Options are: "system", "java" and "nss" (includes Firefox).

## Advanced topics

### Advanced options

```
	-cert-file FILE, -key-file FILE, -p12-file FILE
	    Customize the output paths.

	-client
	    Generate a certificate for client authentication.

	-ecdsa
	    Generate a certificate with an ECDSA key.

	-pkcs12
	    Generate a ".p12" PKCS #12 file, also know as a ".pfx" file,
	    containing certificate and key for legacy applications.

	-csr CSR
	    Generate a certificate based on the supplied CSR. Conflicts with
	    all other flags and arguments except -install, -client and -cert-file.
```

> **Note:** You _must_ place these options before the domain names list.

#### Example

```
mkcert -key-file key.pem -cert-file cert.pem example.com *.example.com
```

### S/MIME

mkcert automatically generates an S/MIME certificate if one of the supplied names is an email address.

```
mkcert filippo@example.com
```

### Mobile devices

For the certificates to be trusted on mobile devices, you will have to install the root CA. It's the `rootCA.pem` file in the folder printed by `mkcert -CAROOT`.

On iOS, you can either use AirDrop, email the CA to yourself, or serve it from an HTTP server. After opening it, you need to [install the profile in Settings > Profile Downloaded](https://github.com/FiloSottile/mkcert/issues/233#issuecomment-690110809) and then [enable full trust in it](https://support.apple.com/en-nz/HT204477).

For Android, you will have to install the CA and then enable user roots in the development build of your app. See [this StackOverflow answer](https://stackoverflow.com/a/22040887/749014).

### Using the root with Node.js

Node does not use the system root store, so it won't accept mkcert certificates automatically. Instead, you will have to set the [`NODE_EXTRA_CA_CERTS`](https://nodejs.org/api/cli.html#cli_node_extra_ca_certs_file) environment variable.

```
export NODE_EXTRA_CA_CERTS="$(mkcert -CAROOT)/rootCA.pem"
```

### Changing the location of the CA files

The CA certificate and its key are stored in an application data folder in the user home. You usually don't have to worry about it, as installation is automated, but the location is printed by `mkcert -CAROOT`.

If you want to manage separate CAs, you can use the environment variable `$CAROOT` to set the folder where mkcert will place and look for the local CA files.

### Installing the CA on other systems

Installing in the trust store does not require the CA key, so you can export the CA certificate and use mkcert to install it in other machines.

* Look for the `rootCA.pem` file in `mkcert -CAROOT`
* copy it to a different machine
* set `$CAROOT` to its directory
* run `mkcert -install`

Remember that mkcert is meant for development purposes, not production, so it should not be used on end users' machines, and that you should *not* export or share `rootCA-key.pem`.
