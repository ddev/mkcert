// Copyright 2018 The mkcert Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// certutilSupported is false on Windows, where mkcert can't use NSS's certutil.
const certutilSupported = runtime.GOOS != "windows"

var (
	hasNSS       bool
	hasCertutil  bool
	certutilPath string
	nssDBs       = defaultNSSDBs(os.Getenv("HOME"))
	firefoxPaths = []string{
		"/usr/bin/firefox",
		"/usr/bin/firefox-nightly",
		"/usr/bin/firefox-developer-edition",
		"/usr/local/bin/firefox",
		"/snap/firefox",
		"/Applications/Firefox.app",
		"/Applications/FirefoxDeveloperEdition.app",
		"/Applications/Firefox Developer Edition.app",
		"/Applications/Firefox Nightly.app",
		"C:\\Program Files\\Mozilla Firefox",
	}
)

func defaultNSSDBs(home string) []string {
	dbs := []string{
		filepath.Join(home, ".pki/nssdb"),
		// Chromium 146 and later create theirs in $XDG_DATA_HOME/pki/nssdb.
		filepath.Join(xdgDir("XDG_DATA_HOME", filepath.Join(home, ".local/share")), "pki/nssdb"),
	}
	dbs = append(dbs, snapNSSDBs(home, "chromium")...)
	dbs = append(dbs, "/etc/pki/nssdb") // CentOS 7
	for _, s := range oldNSSSnaps {
		dbs = append(dbs, snapNSSDBs(home, s.snap)...)
	}
	return dbs
}

// oldNSSSnaps are the browser snaps that ship an NSS too old to trust an entry
// written by a current certutil. certutil itself can't detect this.
// See https://github.com/ddev/mkcert/issues/31.
var oldNSSSnaps = []struct{ snap, browser string }{
	{"brave", "Brave"},
	{"opera", "Opera"},
	{"vivaldi", "Vivaldi"},
}

// snapNSSDBs returns the databases of a Chromium-based snap. Chromium 146 and
// later create theirs in .local/share/pki/nssdb, but keep using .pki/nssdb if
// it already exists.
func snapNSSDBs(home, snap string) []string {
	current := filepath.Join(home, "snap", snap, "current")
	return []string{
		filepath.Join(current, ".pki/nssdb"),
		filepath.Join(current, ".local/share/pki/nssdb"),
	}
}

// xdgDir returns the directory in the environment variable env, or fallback if
// it's unset or relative, which the XDG Base Directory Specification says to
// ignore.
func xdgDir(env, fallback string) string {
	if dir := os.Getenv(env); filepath.IsAbs(dir) {
		return dir
	}
	return fallback
}

func init() {
	allPaths := append(append([]string{}, nssDBs...), firefoxPaths...)
	for _, path := range allPaths {
		if pathExists(path) {
			hasNSS = true
			break
		}
	}
	if !hasNSS {
		// Browsers from Flatpak have no binary in firefoxPaths.
		hasNSS = new(mkcert).forEachNSSProfile(func(string) {}) > 0
	}

	switch runtime.GOOS {
	case "darwin":
		switch {
		case binaryExists("certutil"):
			certutilPath, _ = exec.LookPath("certutil")
			hasCertutil = true
		case binaryExists("/usr/local/opt/nss/bin/certutil"):
			// Check the default Homebrew path, to save executing Ruby. #135
			certutilPath = "/usr/local/opt/nss/bin/certutil"
			hasCertutil = true
		default:
			out, err := exec.Command("brew", "--prefix", "nss").Output()
			if err == nil {
				certutilPath = filepath.Join(strings.TrimSpace(string(out)), "bin", "certutil")
				hasCertutil = pathExists(certutilPath)
			}
		}

	case "linux", "freebsd":
		if hasCertutil = binaryExists("certutil"); hasCertutil {
			certutilPath, _ = exec.LookPath("certutil")
		}
	}
}

func (m *mkcert) checkNSS() bool {
	if !hasCertutil {
		return false
	}
	success := true
	if m.forEachNSSProfile(func(profile string) {
		if !m.checkNSSProfile(profile) {
			success = false
		}
	}) == 0 {
		success = false
	}
	return success
}

func (m *mkcert) checkNSSProfile(profile string) bool {
	return exec.Command(certutilPath, "-V", "-d", profile, "-u", "L", "-n", m.caUniqueName()).Run() == nil
}

func (m *mkcert) installNSS() bool {
	// One broken database shouldn't keep the CA out of the others.
	var failed []string
	if m.forEachNSSProfile(func(profile string) {
		if m.checkNSSProfile(profile) {
			// Leave an entry that works alone. In oldNSSSnaps, one added with
			// an older certutil may be the only kind the browser accepts.
			// certutil -A over such an entry kept it working in testing, so
			// this is a precaution.
			return
		}
		cmd := exec.Command(certutilPath, "-A", "-d", profile, "-t", "C,,", "-n", m.caUniqueName(), "-i", filepath.Join(m.CAROOT, rootName))
		out, err := execCertutil(cmd)
		if err != nil {
			log.Printf("ERROR: failed to execute \"certutil -A -d %s\": %s\n\n%s\n", profile, err, out)
			_, dir, _ := strings.Cut(profile, ":")
			failed = append(failed, dir)
		}
	}) == 0 {
		log.Printf("ERROR: no %s security databases found", NSSBrowsers)
		log.Print(`Start each browser at least once, then run "mkcert -install" again 👈`)
		return false
	}
	if len(failed) > 0 {
		log.Printf("ERROR: the local CA isn't installed in these %s security databases:", NSSBrowsers)
		for _, dir := range failed {
			log.Printf(" - %s", dir)
		}
		log.Fatal(`Fix the certutil errors above, then run "mkcert -install" again 👈`)
	}
	if !m.checkNSS() {
		log.Printf("Installing in %s failed. Please report the issue with details about your environment at https://github.com/FiloSottile/mkcert/issues/new 👎", NSSBrowsers)
		return false
	}
	return true
}

// printNSSDatabases lists the databases mkcert found, so that a browser it
// missed is visible. Call it only when all of them have the CA.
func (m *mkcert) printNSSDatabases() {
	var old []string
	m.forEachNSSProfile(func(profile string) {
		_, dir, _ := strings.Cut(profile, ":")
		log.Printf(" - %s", dir)
		for _, s := range oldNSSSnaps {
			if slices.Contains(snapNSSDBs(os.Getenv("HOME"), s.snap), dir) && !slices.Contains(old, s.browser) {
				old = append(old, s.browser)
			}
		}
	})
	if len(old) > 0 {
		log.Printf("Note: %s from snap may still reject the CA, because snaps can include an NSS version older than your certutil. ℹ️", strings.Join(old, ", "))
	}
}

// uninstallNSS returns the folders of the databases it removed the CA from.
func (m *mkcert) uninstallNSS() (removed []string) {
	m.forEachNSSProfile(func(profile string) {
		if !m.checkNSSProfile(profile) {
			return
		}
		cmd := exec.Command(certutilPath, "-D", "-d", profile, "-n", m.caUniqueName())
		out, err := execCertutil(cmd)
		fatalIfCmdErr(err, "certutil -D -d "+profile, out)
		_, dir, _ := strings.Cut(profile, ":")
		removed = append(removed, dir)
	})
	return removed
}

// execCertutil will execute a "certutil" command and if needed re-execute
// the command with commandWithSudo to work around file permissions.
func execCertutil(cmd *exec.Cmd) ([]byte, error) {
	out, err := cmd.CombinedOutput()
	if err != nil && bytes.Contains(out, []byte("SEC_ERROR_READ_ONLY")) && runtime.GOOS != "windows" {
		origArgs := cmd.Args[1:]
		cmd = commandWithSudo(cmd.Path)
		cmd.Args = append(cmd.Args, origArgs...)
		out, err = cmd.CombinedOutput()
	}
	return out, err
}

func (m *mkcert) forEachNSSProfile(f func(profile string)) (found int) {
	var profiles []string
	profiles = append(profiles, nssDBs...)
	for _, ff := range FirefoxProfiles {
		pp, _ := filepath.Glob(ff)
		profiles = append(profiles, pp...)
	}
	for _, profile := range profiles {
		if stat, err := os.Stat(profile); err != nil || !stat.IsDir() {
			continue
		}
		if pathExists(filepath.Join(profile, "cert9.db")) {
			f("sql:" + profile)
			found++
		} else if pathExists(filepath.Join(profile, "cert8.db")) {
			f("dbm:" + profile)
			found++
		}
	}
	return
}
