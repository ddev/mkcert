// Copyright 2018 The mkcert Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

// These tests run the mkcert binary, so they keep describing its behavior
// when the code behind it changes. MKCERT_UPSTREAM_BIN, a FiloSottile/mkcert
// binary, turns on the compatibility tests; MKCERT_TEST_INSTALL=1 turns on
// the ones that change this machine's trust stores.

var forkBin string

func TestMain(m *testing.M) {
	if out := os.Getenv("MKCERT_FAKE_KEYTOOL"); out != "" {
		fakeKeytool(out)
	}
	dir, err := os.MkdirTemp("", "mkcert-test-bin")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	forkBin = filepath.Join(dir, "mkcert"+exeSuffix())
	if out, err := exec.Command("go", "build", "-o", forkBin, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building mkcert: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// run runs bin in dir with the current environment plus env.
func run(t *testing.T, bin, dir string, env []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustRun(t *testing.T, bin, dir string, env []string, args ...string) string {
	t.Helper()
	out, err := run(t, bin, dir, env, args...)
	require.NoError(t, err, "mkcert %s:\n%s", strings.Join(args, " "), out)
	return out
}

// isolated returns the environment for a run that uses caroot and touches no
// trust store.
func isolated(caroot string) []string {
	return []string{"CAROOT=" + caroot, "TRUST_STORES=none"}
}

func readPEM(t *testing.T, path, blockType string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		require.NotNil(t, block, "no %s block in %s", blockType, path)
		if block.Type == blockType {
			return block.Bytes
		}
	}
}

func readCert(t *testing.T, path string) *x509.Certificate {
	t.Helper()
	cert, err := x509.ParseCertificate(readPEM(t, path, "CERTIFICATE"))
	require.NoError(t, err)
	return cert
}

func readKey(t *testing.T, path string) crypto.PrivateKey {
	t.Helper()
	key, err := x509.ParsePKCS8PrivateKey(readPEM(t, path, "PRIVATE KEY"))
	require.NoError(t, err)
	return key
}

func requireChainsTo(t *testing.T, cert *x509.Certificate, caroot string) {
	t.Helper()
	roots := x509.NewCertPool()
	roots.AddCert(readCert(t, filepath.Join(caroot, rootName)))
	_, err := cert.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
	require.NoError(t, err)
}

func requireValidFor(t *testing.T, cert *x509.Certificate, years, months int) {
	t.Helper()
	// mkcert adds the period in local time, so a change to or from daylight
	// saving time in between makes it an hour shorter or longer in UTC. The
	// binary inherits this process's time zone.
	diff := cert.NotAfter.Sub(cert.NotBefore.In(time.Local).AddDate(years, months, 0))
	require.Less(t, diff.Abs(), time.Minute, "validity from %s to %s", cert.NotBefore, cert.NotAfter)
}

func requireMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, mode, info.Mode().Perm(), path)
}

func listFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func TestNewCA(t *testing.T) {
	caroot, work := t.TempDir(), t.TempDir()
	mustRun(t, forkBin, work, isolated(caroot), "example.test")

	require.Equal(t, []string{rootKeyName, rootName}, listFiles(t, caroot))
	requireMode(t, filepath.Join(caroot, rootName), 0644)
	requireMode(t, filepath.Join(caroot, rootKeyName), 0400)

	ca := readCert(t, filepath.Join(caroot, rootName))
	require.True(t, ca.IsCA)
	require.True(t, ca.MaxPathLenZero)
	require.Equal(t, x509.KeyUsageCertSign, ca.KeyUsage)
	require.Equal(t, []string{"mkcert development CA"}, ca.Subject.Organization)
	require.Len(t, ca.Subject.OrganizationalUnit, 1)
	require.Equal(t, "mkcert "+ca.Subject.OrganizationalUnit[0], ca.Subject.CommonName)
	require.NoError(t, ca.CheckSignatureFrom(ca))
	requireValidFor(t, ca, 10, 0)

	pub, ok := ca.PublicKey.(*rsa.PublicKey)
	require.True(t, ok, "CA key is %T", ca.PublicKey)
	require.Equal(t, 3072, pub.N.BitLen())

	key, ok := readKey(t, filepath.Join(caroot, rootKeyName)).(*rsa.PrivateKey)
	require.True(t, ok)
	require.True(t, pub.Equal(key.Public()))
}

func TestCertificate(t *testing.T) {
	caroot, work := t.TempDir(), t.TempDir()
	hosts := []string{"example.test", "*.example.test", "localhost", "127.0.0.1", "::1", "user@example.test", "https://example.test/path"}
	mustRun(t, forkBin, work, isolated(caroot), hosts...)

	require.Equal(t, []string{"example.test+6-key.pem", "example.test+6.pem"}, listFiles(t, work))
	requireMode(t, filepath.Join(work, "example.test+6-key.pem"), 0600)

	cert := readCert(t, filepath.Join(work, "example.test+6.pem"))
	require.Equal(t, []string{"example.test", "*.example.test", "localhost"}, cert.DNSNames)
	require.Len(t, cert.IPAddresses, 2)
	require.True(t, cert.IPAddresses[0].Equal(net.ParseIP("127.0.0.1")))
	require.True(t, cert.IPAddresses[1].Equal(net.ParseIP("::1")))
	require.Equal(t, []string{"user@example.test"}, cert.EmailAddresses)
	require.Len(t, cert.URIs, 1)
	require.Equal(t, "https://example.test/path", cert.URIs[0].String())

	require.Equal(t, []string{"mkcert development certificate"}, cert.Subject.Organization)
	require.Empty(t, cert.Subject.CommonName)
	require.Equal(t, x509.KeyUsageKeyEncipherment|x509.KeyUsageDigitalSignature, cert.KeyUsage)
	require.Equal(t, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageEmailProtection}, cert.ExtKeyUsage)
	requireValidFor(t, cert, 2, 3)
	requireChainsTo(t, cert, caroot)

	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	require.True(t, ok, "certificate key is %T", cert.PublicKey)
	require.Equal(t, 2048, pub.N.BitLen())
	key := readKey(t, filepath.Join(work, "example.test+6-key.pem")).(crypto.Signer)
	require.True(t, pub.Equal(key.Public()))
}

func TestFileNames(t *testing.T) {
	caroot := t.TempDir()
	tests := []struct {
		args  []string
		files []string
	}{
		{[]string{"example.test"}, []string{"example.test-key.pem", "example.test.pem"}},
		{[]string{"*.example.test"}, []string{"_wildcard.example.test-key.pem", "_wildcard.example.test.pem"}},
		{[]string{"::1", "localhost"}, []string{"__1+1-key.pem", "__1+1.pem"}},
		// Upstream v1.4.4 fails here, trying to write into ./https_/.
		{[]string{"https://example.test/path"}, []string{"https___example.test_path-key.pem", "https___example.test_path.pem"}},
		{[]string{"-client", "example.test"}, []string{"example.test-client-key.pem", "example.test-client.pem"}},
		{[]string{"-pkcs12", "example.test", "localhost"}, []string{"example.test+1.p12"}},
		{[]string{"-cert-file", "both.pem", "-key-file", "both.pem", "example.test"}, []string{"both.pem"}},
		{[]string{"-pkcs12", "-p12-file", "custom.pfx", "example.test"}, []string{"custom.pfx"}},
	}
	for _, tc := range tests {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			work := t.TempDir()
			mustRun(t, forkBin, work, isolated(caroot), tc.args...)
			require.Equal(t, tc.files, listFiles(t, work))
		})
	}
}

func TestCombinedFile(t *testing.T) {
	caroot, work := t.TempDir(), t.TempDir()
	mustRun(t, forkBin, work, isolated(caroot), "-cert-file", "both.pem", "-key-file", "both.pem", "example.test")
	path := filepath.Join(work, "both.pem")
	requireMode(t, path, 0600)
	cert := readCert(t, path)
	key := readKey(t, path).(crypto.Signer)
	require.True(t, cert.PublicKey.(*rsa.PublicKey).Equal(key.Public()))
}

func TestClientCertificate(t *testing.T) {
	caroot, work := t.TempDir(), t.TempDir()
	mustRun(t, forkBin, work, isolated(caroot), "-client", "example.test")
	cert := readCert(t, filepath.Join(work, "example.test-client.pem"))
	require.Equal(t, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}, cert.ExtKeyUsage)
}

func TestECDSA(t *testing.T) {
	t.Run("leaf with an RSA CA", func(t *testing.T) {
		caroot, work := t.TempDir(), t.TempDir()
		mustRun(t, forkBin, work, isolated(caroot), "first.test")
		mustRun(t, forkBin, work, isolated(caroot), "-ecdsa", "example.test")
		cert := readCert(t, filepath.Join(work, "example.test.pem"))
		pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
		require.True(t, ok, "certificate key is %T", cert.PublicKey)
		require.Equal(t, elliptic.P256(), pub.Curve)
		requireChainsTo(t, cert, caroot)
	})
	t.Run("new CA", func(t *testing.T) {
		caroot, work := t.TempDir(), t.TempDir()
		mustRun(t, forkBin, work, isolated(caroot), "-ecdsa", "example.test")
		ca := readCert(t, filepath.Join(caroot, rootName))
		pub, ok := ca.PublicKey.(*ecdsa.PublicKey)
		require.True(t, ok, "CA key is %T", ca.PublicKey)
		require.Equal(t, elliptic.P256(), pub.Curve)
	})
}

func TestPKCS12(t *testing.T) {
	caroot, work := t.TempDir(), t.TempDir()
	mustRun(t, forkBin, work, isolated(caroot), "-pkcs12", "example.test", "localhost")
	// It holds the private key. Upstream v1.4.4 writes it with mode 0644.
	requireMode(t, filepath.Join(work, "example.test+1.p12"), 0600)
	data, err := os.ReadFile(filepath.Join(work, "example.test+1.p12"))
	require.NoError(t, err)

	key, cert, caCerts, err := pkcs12.DecodeChain(data, "changeit")
	require.NoError(t, err)
	require.Equal(t, "example.test", cert.Subject.CommonName)
	require.Equal(t, []string{"example.test", "localhost"}, cert.DNSNames)
	require.True(t, cert.PublicKey.(*rsa.PublicKey).Equal(key.(crypto.Signer).Public()))
	require.Len(t, caCerts, 1)
	require.Equal(t, readCert(t, filepath.Join(caroot, rootName)).Raw, caCerts[0].Raw)
	requireChainsTo(t, cert, caroot)
}

func writeCSR(t *testing.T, path string, tpl *x509.CertificateRequest) crypto.PublicKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.CreateCertificateRequest(rand.Reader, tpl, key)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}), 0644))
	return key.Public()
}

func TestCSR(t *testing.T) {
	t.Run("with SANs", func(t *testing.T) {
		caroot, work := t.TempDir(), t.TempDir()
		pub := writeCSR(t, filepath.Join(work, "req.csr"), &x509.CertificateRequest{
			Subject:  pkix.Name{CommonName: "csr.example.test"},
			DNSNames: []string{"csr.example.test", "alt.example.test"},
		})
		mustRun(t, forkBin, work, isolated(caroot), "-csr", "req.csr")
		require.Equal(t, []string{"csr.example.test+1.pem", "req.csr"}, listFiles(t, work))

		cert := readCert(t, filepath.Join(work, "csr.example.test+1.pem"))
		require.Equal(t, []string{"csr.example.test", "alt.example.test"}, cert.DNSNames)
		require.True(t, pub.(*ecdsa.PublicKey).Equal(cert.PublicKey))
		require.Equal(t, x509.KeyUsageKeyEncipherment|x509.KeyUsageDigitalSignature, cert.KeyUsage)
		require.Equal(t, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, cert.ExtKeyUsage)
		requireValidFor(t, cert, 2, 3)
		requireChainsTo(t, cert, caroot)
	})
	t.Run("Common Name only", func(t *testing.T) {
		caroot, work := t.TempDir(), t.TempDir()
		writeCSR(t, filepath.Join(work, "req.csr"), &x509.CertificateRequest{
			Subject: pkix.Name{CommonName: "cn.example.test"},
		})
		mustRun(t, forkBin, work, isolated(caroot), "-csr", "req.csr")
		cert := readCert(t, filepath.Join(work, "cn.example.test.pem"))
		require.Equal(t, []string{"cn.example.test"}, cert.DNSNames)
	})
	t.Run("with -client", func(t *testing.T) {
		caroot, work := t.TempDir(), t.TempDir()
		writeCSR(t, filepath.Join(work, "req.csr"), &x509.CertificateRequest{
			Subject:  pkix.Name{CommonName: "csr.example.test"},
			DNSNames: []string{"csr.example.test"},
		})
		mustRun(t, forkBin, work, isolated(caroot), "-client", "-csr", "req.csr")
		require.Equal(t, []string{"csr.example.test-client.pem", "req.csr"}, listFiles(t, work))
		cert := readCert(t, filepath.Join(work, "csr.example.test-client.pem"))
		require.Equal(t, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}, cert.ExtKeyUsage)
		requireChainsTo(t, cert, caroot)
	})
}

// defaultCAROOTEnv returns an environment without CAROOT, and the CAROOT
// mkcert should pick in it.
func defaultCAROOTEnv(t *testing.T) ([]string, string) {
	home := t.TempDir()
	env := []string{"CAROOT=", "HOME=" + home, "XDG_DATA_HOME=", "LocalAppData=" + filepath.Join(home, "AppData", "Local")}
	switch runtime.GOOS {
	case "windows":
		return env, filepath.Join(home, "AppData", "Local", "mkcert")
	case "darwin":
		return env, filepath.Join(home, "Library", "Application Support", "mkcert")
	default:
		return env, filepath.Join(home, ".local", "share", "mkcert")
	}
}

func TestCAROOTFlag(t *testing.T) {
	t.Run("from $CAROOT", func(t *testing.T) {
		caroot := t.TempDir()
		out := mustRun(t, forkBin, t.TempDir(), isolated(caroot), "-CAROOT")
		require.Equal(t, caroot, strings.TrimRight(out, "\r\n"))
	})
	t.Run("default", func(t *testing.T) {
		env, want := defaultCAROOTEnv(t)
		out := mustRun(t, forkBin, t.TempDir(), env, "-CAROOT")
		require.Equal(t, want, strings.TrimRight(out, "\r\n"))
	})
	if runtime.GOOS != "windows" {
		t.Run("from $XDG_DATA_HOME", func(t *testing.T) {
			env, _ := defaultCAROOTEnv(t)
			xdg := t.TempDir()
			out := mustRun(t, forkBin, t.TempDir(), append(env, "XDG_DATA_HOME="+xdg), "-CAROOT")
			require.Equal(t, filepath.Join(xdg, "mkcert"), strings.TrimRight(out, "\r\n"))
		})
	}
}

func TestErrors(t *testing.T) {
	caroot := t.TempDir()
	tests := [][]string{
		{"-install", "-uninstall"},
		{"-CAROOT", "-install"},
		{"-csr", "req.csr", "-ecdsa"},
		{"-csr", "req.csr", "example.test"},
		{"not a hostname"},
	}
	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			out, err := run(t, forkBin, t.TempDir(), isolated(caroot), args...)
			require.Error(t, err, out)
			require.Contains(t, out, "ERROR:")
		})
	}
}

func TestMissingCAKey(t *testing.T) {
	caroot, work := t.TempDir(), t.TempDir()
	mustRun(t, forkBin, work, isolated(caroot), "first.test")
	keyPath := filepath.Join(caroot, rootKeyName)
	require.NoError(t, os.Chmod(keyPath, 0600))
	require.NoError(t, os.Remove(keyPath))

	out, err := run(t, forkBin, work, isolated(caroot), "example.test")
	require.Error(t, err)
	require.Contains(t, out, "the CA key (rootCA-key.pem) is missing")
	out = mustRun(t, forkBin, work, isolated(caroot), "-CAROOT")
	require.Equal(t, caroot, strings.TrimRight(out, "\r\n"))
}

// convertCAKey rewrites caroot's PKCS#8 CA key as PKCS#1 (RSA) or SEC1 (EC),
// the formats tools such as OpenSSL write.
func convertCAKey(t *testing.T, caroot string) {
	t.Helper()
	path := filepath.Join(caroot, rootKeyName)
	var block *pem.Block
	switch key := readKey(t, path).(type) {
	case *rsa.PrivateKey:
		block = &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}
	case *ecdsa.PrivateKey:
		der, err := x509.MarshalECPrivateKey(key)
		require.NoError(t, err)
		block = &pem.Block{Type: "EC PRIVATE KEY", Bytes: der}
	default:
		t.Fatalf("unexpected CA key type %T", key)
	}
	require.NoError(t, os.Chmod(path, 0600))
	require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(block), 0600))
}

// TestCAKeyFormats checks that mkcert issues certificates from a CA whose key
// is in PKCS#1 or SEC1 format, as when the CA was created by another tool.
func TestCAKeyFormats(t *testing.T) {
	for name, args := range map[string][]string{"RSA, PKCS#1": nil, "EC, SEC1": {"-ecdsa"}} {
		t.Run(name, func(t *testing.T) {
			caroot, work := t.TempDir(), t.TempDir()
			mustRun(t, forkBin, work, isolated(caroot), append(args, "first.test")...)
			convertCAKey(t, caroot)
			key, err := os.ReadFile(filepath.Join(caroot, rootKeyName))
			require.NoError(t, err)

			mustRun(t, forkBin, work, isolated(caroot), "example.test")
			requireChainsTo(t, readCert(t, filepath.Join(work, "example.test.pem")), caroot)
			after, err := os.ReadFile(filepath.Join(caroot, rootKeyName))
			require.NoError(t, err)
			require.Equal(t, key, after, "mkcert rewrote the CA key")
		})
	}
}
