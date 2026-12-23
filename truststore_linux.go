// Copyright 2018 The mkcert Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var (
	FirefoxProfiles = append([]string{
		os.Getenv("HOME") + "/.mozilla/firefox/*",
		os.Getenv("HOME") + "/.mozilla/firefox-esr/*",
		os.Getenv("HOME") + "/.mozilla/firefox-trunk/*",
		// New profiles in current Firefox versions.
		xdgDir("XDG_CONFIG_HOME", os.Getenv("HOME")+"/.config") + "/mozilla/firefox/*",
		os.Getenv("HOME") + "/snap/firefox/common/.mozilla/firefox/*",
		// Flatpak. Firefox keeps using .mozilla if it already exists.
		os.Getenv("HOME") + "/.var/app/org.mozilla.firefox/.mozilla/firefox/*",
		os.Getenv("HOME") + "/.var/app/org.mozilla.firefox/config/mozilla/firefox/*",
	}, firefoxForkProfiles(os.Getenv("HOME"))...)
	NSSBrowsers = "Firefox and/or Chrome/Chromium"

	SystemTrustFilename string
	SystemTrustCommand  []string
	// CertutilInstallHelp is empty if the package manager is unknown.
	CertutilInstallHelp string
)

// firefoxForkProfiles returns the profile folders of browsers based on Firefox.
// Like Firefox, they use a folder in $XDG_CONFIG_HOME unless the older one in
// $HOME already exists. Flatpak gives each app its own version of both.
func firefoxForkProfiles(home string) (globs []string) {
	for _, b := range []struct{ old, current, flatpak string }{
		{".zen", "zen", "app.zen_browser.zen"},
		{".librewolf", "librewolf/librewolf", "io.gitlab.librewolf-community"},
		{".floorp", "floorp", "one.ablaze.floorp"},
		{".waterfox", "waterfox", "net.waterfox.waterfox"},
	} {
		app := filepath.Join(home, ".var/app", b.flatpak)
		globs = append(globs,
			filepath.Join(home, b.old, "*"),
			filepath.Join(xdgDir("XDG_CONFIG_HOME", filepath.Join(home, ".config")), b.current, "*"),
			filepath.Join(app, b.old, "*"),
			filepath.Join(app, "config", b.current, "*"),
		)
	}
	return globs
}

func init() {
	switch {
	case binaryExists("apt"):
		CertutilInstallHelp = "apt install libnss3-tools"
	case binaryExists("yum"):
		CertutilInstallHelp = "yum install nss-tools"
	case binaryExists("zypper"):
		CertutilInstallHelp = "zypper install mozilla-nss-tools"
	case binaryExists("pacman"):
		CertutilInstallHelp = "pacman -S nss"
	case binaryExists("apk"):
		CertutilInstallHelp = "apk add nss-tools"
	}
	if pathExists("/etc/pki/ca-trust/source/anchors/") {
		SystemTrustFilename = "/etc/pki/ca-trust/source/anchors/%s.pem"
		SystemTrustCommand = []string{"update-ca-trust", "extract"}
	} else if pathExists("/usr/local/share/ca-certificates/") {
		SystemTrustFilename = "/usr/local/share/ca-certificates/%s.crt"
		SystemTrustCommand = []string{"update-ca-certificates"}
	} else if pathExists("/etc/ca-certificates/trust-source/anchors/") {
		SystemTrustFilename = "/etc/ca-certificates/trust-source/anchors/%s.crt"
		SystemTrustCommand = []string{"trust", "extract-compat"}
	} else if pathExists("/usr/share/pki/trust/anchors") {
		SystemTrustFilename = "/usr/share/pki/trust/anchors/%s.pem"
		SystemTrustCommand = []string{"update-ca-certificates"}
	}
}

func (m *mkcert) systemTrustFilename() string {
	return fmt.Sprintf(SystemTrustFilename, strings.Replace(m.caUniqueName(), " ", "_", -1))
}

func (m *mkcert) installPlatform() bool {
	if SystemTrustCommand == nil {
		log.Printf("Installing to the system store is not yet supported on this Linux 😣 but %s will still work.", NSSBrowsers)
		log.Printf("You can also manually install the root certificate at %q.", filepath.Join(m.CAROOT, rootName))
		return false
	}

	cert, err := os.ReadFile(filepath.Join(m.CAROOT, rootName))
	fatalIfErr(err, "failed to read root certificate")

	cmd := commandWithSudo("tee", m.systemTrustFilename())
	cmd.Stdin = bytes.NewReader(cert)
	out, err := cmd.CombinedOutput()
	fatalIfCmdErr(err, "tee", out)

	cmd = commandWithSudo(SystemTrustCommand...)
	out, err = cmd.CombinedOutput()
	fatalIfCmdErr(err, strings.Join(SystemTrustCommand, " "), out)

	return true
}

func (m *mkcert) uninstallPlatform() bool {
	if SystemTrustCommand == nil {
		return false
	}

	cmd := commandWithSudo("rm", "-f", m.systemTrustFilename())
	out, err := cmd.CombinedOutput()
	fatalIfCmdErr(err, "rm", out)

	// We used to install under non-unique filenames.
	legacyFilename := fmt.Sprintf(SystemTrustFilename, "mkcert-rootCA")
	if pathExists(legacyFilename) {
		cmd := commandWithSudo("rm", "-f", legacyFilename)
		out, err := cmd.CombinedOutput()
		fatalIfCmdErr(err, "rm (legacy filename)", out)
	}

	command := SystemTrustCommand
	if strings.HasPrefix(SystemTrustFilename, "/usr/local/share/ca-certificates/") {
		// Without --fresh, Debian's update-ca-certificates leaves a dangling
		// link to the CA, and Ubuntu 26.04 keeps the CA in Java's trust store.
		command = append(slices.Clone(command), "--fresh")
	}
	cmd = commandWithSudo(command...)
	out, err = cmd.CombinedOutput()
	fatalIfCmdErr(err, strings.Join(command, " "), out)

	return true
}
