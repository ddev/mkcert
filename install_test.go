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
	// Each location is relative to HOME. xdgDataHome, also relative to HOME,
	// sets XDG_DATA_HOME, which is otherwise empty.
	tests := map[string]struct{ location, xdgDataHome string }{
		// Chromium 146 and later, when there is no ~/.pki/nssdb.
		"Chromium in ~/.local/share": {location: ".local/share/pki/nssdb"},
		"Chromium in $XDG_DATA_HOME": {location: "data/pki/nssdb", xdgDataHome: "data"},
		"Firefox":                    {location: ".mozilla/firefox/test.default"},
		"Firefox ESR":                {location: ".mozilla/firefox-esr/test.default"},
		"Firefox Nightly on Ubuntu":  {location: ".mozilla/firefox-trunk/test.default"},
		"Firefox snap":               {location: "snap/firefox/common/.mozilla/firefox/test.default"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			home, caroot, work := t.TempDir(), t.TempDir(), t.TempDir()
			db := filepath.Join(home, filepath.FromSlash(tc.location))
			createNSSDB(t, certutil, db)
			if !strings.Contains(name, "Chromium") {
				// mkcert uses NSS only when it finds a Firefox binary or an NSS
				// directory. An empty ~/.pki/nssdb is one, but isn't a database.
				require.NoError(t, os.MkdirAll(filepath.Join(home, ".pki", "nssdb"), 0700))
			}

			xdgDataHome := ""
			if tc.xdgDataHome != "" {
				xdgDataHome = filepath.Join(home, tc.xdgDataHome)
			}
			env := []string{"HOME=" + home, "XDG_DATA_HOME=" + xdgDataHome, "CAROOT=" + caroot, "TRUST_STORES=nss"}
			out := mustRun(t, forkBin, work, env, "-install")
			require.NotContains(t, out, "security databases found", out)

			nickname := "mkcert development CA " + readCert(t, filepath.Join(caroot, rootName)).SerialNumber.String()
			listed, err := exec.Command(certutil, "-d", "sql:"+db, "-L", "-n", nickname).CombinedOutput()
			require.NoError(t, err, "the CA isn't in %s:\n%s\n-install said:\n%s", db, listed, out)
		})
	}
}
