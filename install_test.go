// Copyright 2018 The mkcert Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// requireCertutil returns the path of NSS's certutil, or skips the test.
func requireCertutil(t *testing.T) string {
	t.Helper()
	if os.Getenv("MKCERT_TEST_INSTALL") != "1" {
		t.Skip("MKCERT_TEST_INSTALL is not 1")
	}
	if runtime.GOOS != "linux" {
		t.Skip("NSS database locations are tested on Linux")
	}
	certutil, err := exec.LookPath("certutil")
	if err != nil {
		t.Skip("certutil is not installed")
	}
	return certutil
}

func createNSSDB(t *testing.T, certutil, dir string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0700))
	out, err := exec.Command(certutil, "-d", "sql:"+dir, "-N", "--empty-password").CombinedOutput()
	require.NoError(t, err, string(out))
}

// TestInstallNSSLocations checks that -install finds the NSS database of each
// browser in its default location, under a temporary HOME.
func TestInstallNSSLocations(t *testing.T) {
	certutil := requireCertutil(t)
	// Each location is relative to HOME. xdgDataHome and xdgConfigHome, also
	// relative to HOME, set the XDG variables, which are otherwise empty.
	tests := map[string]struct{ location, xdgDataHome, xdgConfigHome string }{
		// Chromium 146 and later, when there is no ~/.pki/nssdb.
		"Chromium in ~/.local/share": {location: ".local/share/pki/nssdb"},
		"Chromium in $XDG_DATA_HOME": {location: "data/pki/nssdb", xdgDataHome: "data"},
		"Chromium snap":              {location: "snap/chromium/current/.local/share/pki/nssdb"},
		"Brave snap":                 {location: "snap/brave/current/.local/share/pki/nssdb"},
		"Opera snap":                 {location: "snap/opera/current/.local/share/pki/nssdb"},
		"Vivaldi snap":               {location: "snap/vivaldi/current/.local/share/pki/nssdb"},
		// Chromium-based snaps keep using .pki/nssdb if it already exists.
		"Chromium snap, old folder":    {location: "snap/chromium/current/.pki/nssdb"},
		"Brave snap, old folder":       {location: "snap/brave/current/.pki/nssdb"},
		"Opera snap, old folder":       {location: "snap/opera/current/.pki/nssdb"},
		"Vivaldi snap, old folder":     {location: "snap/vivaldi/current/.pki/nssdb"},
		"Firefox":                      {location: ".mozilla/firefox/test.default"},
		"Firefox in ~/.config":         {location: ".config/mozilla/firefox/test.default"},
		"Firefox in $XDG_CONFIG_HOME":  {location: "config/mozilla/firefox/test.default", xdgConfigHome: "config"},
		"Firefox Flatpak":              {location: ".var/app/org.mozilla.firefox/config/mozilla/firefox/test.default"},
		"Firefox Flatpak, old profile": {location: ".var/app/org.mozilla.firefox/.mozilla/firefox/test.default"},
		"Zen":                          {location: ".config/zen/test.default"},
		"Zen in $XDG_CONFIG_HOME":      {location: "config/zen/test.default", xdgConfigHome: "config"},
		"Zen, old profile":             {location: ".zen/test.default"},
		"Zen Flatpak":                  {location: ".var/app/app.zen_browser.zen/.zen/test.default"},
		"LibreWolf":                    {location: ".config/librewolf/librewolf/test.default"},
		"LibreWolf, old profile":       {location: ".librewolf/test.default"},
		"LibreWolf Flatpak":            {location: ".var/app/io.gitlab.librewolf-community/config/librewolf/librewolf/test.default"},
		"Floorp":                       {location: ".config/floorp/test.default"},
		"Floorp, old profile":          {location: ".floorp/test.default"},
		"Floorp Flatpak":               {location: ".var/app/one.ablaze.floorp/.floorp/test.default"},
		"Waterfox":                     {location: ".waterfox/test.default"},
		"Waterfox Flatpak":             {location: ".var/app/net.waterfox.waterfox/.waterfox/test.default"},
		"Firefox ESR":                  {location: ".mozilla/firefox-esr/test.default"},
		"Firefox Nightly on Ubuntu":    {location: ".mozilla/firefox-trunk/test.default"},
		"Firefox snap":                 {location: "snap/firefox/common/.mozilla/firefox/test.default"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			home, caroot, work := t.TempDir(), t.TempDir(), t.TempDir()
			db := filepath.Join(home, filepath.FromSlash(tc.location))
			createNSSDB(t, certutil, db)

			env := nssEnv(home, caroot)
			if tc.xdgDataHome != "" {
				env = append(env, "XDG_DATA_HOME="+filepath.Join(home, tc.xdgDataHome))
			}
			if tc.xdgConfigHome != "" {
				env = append(env, "XDG_CONFIG_HOME="+filepath.Join(home, tc.xdgConfigHome))
			}
			out := mustRun(t, forkBin, work, env, "-install")
			require.Contains(t, out, "is now installed in the")
			require.Contains(t, out, " - "+db+"\n")
			wantNote := strings.HasPrefix(name, "Brave snap") || strings.HasPrefix(name, "Opera snap") || strings.HasPrefix(name, "Vivaldi snap")
			require.Equal(t, wantNote, strings.Contains(out, "from snap may still reject the CA"), out)

			listed, err := exec.Command(certutil, "-d", "sql:"+db, "-L", "-n", caNickname(t, caroot)).CombinedOutput()
			require.NoError(t, err, "the CA isn't in %s:\n%s\n-install said:\n%s", db, listed, out)

			out = mustRun(t, forkBin, work, env, "-install")
			require.Contains(t, out, "is already installed in the")
			require.Contains(t, out, " - "+db+"\n")

			mustRun(t, forkBin, work, env, "-uninstall")
			require.Error(t, exec.Command(certutil, "-d", "sql:"+db, "-L", "-n", caNickname(t, caroot)).Run(), "the CA is still in %s", db)
		})
	}
}

// nssEnv returns an environment that limits mkcert to NSS databases in home.
func nssEnv(home, caroot string) []string {
	return []string{"HOME=" + home, "XDG_DATA_HOME=", "XDG_CONFIG_HOME=", "CAROOT=" + caroot, "TRUST_STORES=nss"}
}

func caNickname(t *testing.T, caroot string) string {
	t.Helper()
	return "mkcert development CA " + readCert(t, filepath.Join(caroot, rootName)).SerialNumber.String()
}

// TestInstallNSSKeepsWorkingEntry checks that adding the CA to one database
// doesn't rewrite the entry in another that already has it.
func TestInstallNSSKeepsWorkingEntry(t *testing.T) {
	certutil := requireCertutil(t)
	home, caroot, work := t.TempDir(), t.TempDir(), t.TempDir()
	env := nssEnv(home, caroot)
	first := filepath.Join(home, ".pki", "nssdb")
	second := filepath.Join(home, ".config", "mozilla", "firefox", "test.default")

	createNSSDB(t, certutil, first)
	mustRun(t, forkBin, work, env, "-install")
	// Trust flags that mkcert doesn't use show whether it writes the entry again.
	trust := func(db string) string {
		t.Helper()
		out, err := exec.Command(certutil, "-d", "sql:"+db, "-L").CombinedOutput()
		require.NoError(t, err, string(out))
		return string(out)
	}
	out, err := exec.Command(certutil, "-d", "sql:"+first, "-M", "-t", "C,C,", "-n", caNickname(t, caroot)).CombinedOutput()
	require.NoError(t, err, string(out))

	createNSSDB(t, certutil, second)
	installed := mustRun(t, forkBin, work, env, "-install")
	require.Contains(t, installed, " - "+first+"\n")
	require.Contains(t, installed, " - "+second+"\n")
	require.Contains(t, trust(first), "C,C,")
	require.Contains(t, trust(second), "C,,")
}

// TestInstallNSSNoDatabase checks the hint for a browser that never started.
func TestInstallNSSNoDatabase(t *testing.T) {
	certutil := requireCertutil(t)
	if pathExists("/etc/pki/nssdb/cert9.db") || pathExists("/etc/pki/nssdb/cert8.db") {
		t.Skip("this machine has a system-wide NSS database")
	}
	home := t.TempDir()
	// mkcert uses NSS only when it finds a Firefox binary or an NSS directory.
	// An empty ~/.pki/nssdb is one, but isn't a database.
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".pki", "nssdb"), 0700))
	// Without a package manager in PATH, mkcert knows no command to install certutil.
	bin := t.TempDir()
	require.NoError(t, os.Symlink(certutil, filepath.Join(bin, "certutil")))
	env := append(nssEnv(home, t.TempDir()), "PATH="+bin)
	out := mustRun(t, forkBin, t.TempDir(), env, "-install")
	require.NotContains(t, out, "not available on your platform")
	require.Contains(t, out, "security databases found")
	require.Contains(t, out, "Start each browser at least once")
	require.NotContains(t, out, "is now installed")
}

// TestInstallNSSSnapBothFolders checks a snap with a database in both folders
// that its browser may use.
func TestInstallNSSSnapBothFolders(t *testing.T) {
	certutil := requireCertutil(t)
	home, caroot := t.TempDir(), t.TempDir()
	oldDB := filepath.Join(home, "snap", "brave", "current", ".pki", "nssdb")
	newDB := filepath.Join(home, "snap", "brave", "current", ".local", "share", "pki", "nssdb")
	createNSSDB(t, certutil, oldDB)
	createNSSDB(t, certutil, newDB)

	out := mustRun(t, forkBin, t.TempDir(), nssEnv(home, caroot), "-install")
	require.Contains(t, out, " - "+oldDB+"\n")
	require.Contains(t, out, " - "+newDB+"\n")
	require.Contains(t, out, "Note: Brave from snap may still reject the CA", out)
	for _, db := range []string{oldDB, newDB} {
		listed, err := exec.Command(certutil, "-d", "sql:"+db, "-L", "-n", caNickname(t, caroot)).CombinedOutput()
		require.NoError(t, err, "the CA isn't in %s:\n%s", db, listed)
	}
}

// TestInstallNSSFailedDatabases checks that databases certutil can't write to
// don't keep the CA out of the databases after them.
func TestInstallNSSFailedDatabases(t *testing.T) {
	certutil := requireCertutil(t)
	home, caroot := t.TempDir(), t.TempDir()
	// mkcert checks them in this order.
	first := filepath.Join(home, ".pki", "nssdb")
	corrupt := filepath.Join(home, ".local", "share", "pki", "nssdb")
	locked := filepath.Join(home, ".mozilla", "firefox", "a.password")
	last := filepath.Join(home, ".mozilla", "firefox", "test.default")
	for _, db := range []string{first, corrupt, last} {
		createNSSDB(t, certutil, db)
	}
	require.NoError(t, os.WriteFile(filepath.Join(corrupt, "cert9.db"), []byte("not a database"), 0600))
	passwordFile := filepath.Join(t.TempDir(), "password")
	require.NoError(t, os.WriteFile(passwordFile, []byte("secret\n"), 0600))
	require.NoError(t, os.MkdirAll(locked, 0700))
	created, err := exec.Command(certutil, "-N", "-d", "sql:"+locked, "-f", passwordFile).CombinedOutput()
	require.NoError(t, err, string(created))

	out, err := run(t, forkBin, t.TempDir(), nssEnv(home, caroot), "-install")
	require.Error(t, err, out)
	require.Contains(t, out, "isn't installed in these")
	require.Contains(t, out, " - "+corrupt+"\n")
	require.Contains(t, out, " - "+locked+"\n")
	require.NotContains(t, out, " - "+first+"\n")
	require.NotContains(t, out, " - "+last+"\n")
	require.Contains(t, out, "SEC_ERROR_TOKEN_NOT_LOGGED_IN")
	require.Contains(t, out, "Fix the certutil errors above")

	for _, db := range []string{first, last} {
		listed, err := exec.Command(certutil, "-d", "sql:"+db, "-L", "-n", caNickname(t, caroot)).CombinedOutput()
		require.NoError(t, err, "the CA isn't in %s:\n%s\n-install said:\n%s", db, listed, out)
	}
}

// TestUninstallNSSDatabases checks that -uninstall lists the NSS databases it
// removed the CA from.
func TestUninstallNSSDatabases(t *testing.T) {
	certutil := requireCertutil(t)
	home, caroot, work := t.TempDir(), t.TempDir(), t.TempDir()
	dbs := []string{
		filepath.Join(home, ".pki", "nssdb"),
		filepath.Join(home, ".mozilla", "firefox", "test.default"),
	}
	for _, db := range dbs {
		createNSSDB(t, certutil, db)
	}
	env := nssEnv(home, caroot)
	mustRun(t, forkBin, work, env, "-install")

	out := mustRun(t, forkBin, work, env, "-uninstall")
	require.Contains(t, out, "is now uninstalled from the Firefox and/or Chrome/Chromium trust store(s)")
	for _, db := range dbs {
		require.Contains(t, out, " - "+db+"\n")
	}

	// Nothing is left to remove.
	out = mustRun(t, forkBin, work, env, "-uninstall")
	require.NotContains(t, out, "is now uninstalled", out)
	require.Contains(t, out, "No trusted local CA was found in the Firefox and/or Chrome/Chromium trust store(s)")
}

// TestNSSWithoutCertutil checks what mkcert says when there is a browser
// database but no certutil. It changes no trust store, so it always runs.
func TestNSSWithoutCertutil(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the package managers are Linux ones")
	}
	tests := map[string]struct{ packageManager, help string }{
		"apt":     {"apt", `"certutil" with "apt install libnss3-tools"`},
		"yum":     {"yum", `"certutil" with "yum install nss-tools"`},
		"zypper":  {"zypper", `"certutil" with "zypper install mozilla-nss-tools"`},
		"pacman":  {"pacman", `"certutil" with "pacman -S nss"`},
		"apk":     {"apk", `"certutil" with "apk add nss-tools"`},
		"unknown": {"", `"certutil" from NSS (Network Security Services)`},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			home, bin, work := t.TempDir(), t.TempDir(), t.TempDir()
			db := filepath.Join(home, ".pki", "nssdb")
			require.NoError(t, os.MkdirAll(db, 0700))
			require.NoError(t, os.WriteFile(filepath.Join(db, "cert9.db"), nil, 0600))
			if tc.packageManager != "" {
				require.NoError(t, os.WriteFile(filepath.Join(bin, tc.packageManager), nil, 0755))
			}
			env := append(nssEnv(home, t.TempDir()), "PATH="+bin)

			out := mustRun(t, forkBin, work, env, "-install")
			require.Contains(t, out, `"certutil" is not available, so the CA can't be automatically installed`)
			require.Contains(t, out, "Install "+tc.help+` and re-run "mkcert -install"`)
			require.NotContains(t, out, "not available on your platform")

			out = mustRun(t, forkBin, work, env, "example.test")
			require.Contains(t, out, "the local CA is not installed in the Firefox and/or Chrome/Chromium trust store")

			out = mustRun(t, forkBin, work, env, "-uninstall")
			require.Contains(t, out, `"certutil" is not available, so the CA can't be automatically uninstalled`)
			require.Contains(t, out, "You can install "+tc.help+` and re-run "mkcert -uninstall"`)
		})
	}
}

// TestUninstallNotInstalledOnWindows checks that -uninstall doesn't fail when
// the CA isn't in the system store. This changes no trust store.
func TestUninstallNotInstalledOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("elsewhere, -uninstall may ask for sudo")
	}
	out := mustRun(t, forkBin, t.TempDir(), []string{"CAROOT=" + t.TempDir(), "TRUST_STORES=system"}, "-uninstall")
	require.Contains(t, out, "The local CA was not found in the system trust store.")
	require.NotContains(t, out, "is now uninstalled")
}
