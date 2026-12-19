// Copyright 2018 The mkcert Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// TestInstallChromiumLocalShareNSS checks that -install finds the NSS
// database that Chromium 146 and later create in ~/.local/share/pki/nssdb
// when there is no ~/.pki/nssdb.
func TestInstallChromiumLocalShareNSS(t *testing.T) {
	certutil := requireCertutil(t)
	home, caroot, work := t.TempDir(), t.TempDir(), t.TempDir()
	db := filepath.Join(home, ".local", "share", "pki", "nssdb")
	require.NoError(t, os.MkdirAll(db, 0700))
	out, err := exec.Command(certutil, "-d", "sql:"+db, "-N", "--empty-password").CombinedOutput()
	require.NoError(t, err, string(out))

	env := []string{"HOME=" + home, "CAROOT=" + caroot, "TRUST_STORES=nss"}
	out = []byte(mustRun(t, forkBin, work, env, "-install"))
	require.NotContains(t, string(out), "no Firefox and/or Chrome/Chromium security databases found")

	nickname := "mkcert development CA " + readCert(t, filepath.Join(caroot, rootName)).SerialNumber.String()
	out, err = exec.Command(certutil, "-d", "sql:"+db, "-L", "-n", nickname).CombinedOutput()
	require.NoError(t, err, "the CA isn't in %s:\n%s", db, out)
}
