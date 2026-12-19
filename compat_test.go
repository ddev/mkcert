// Copyright 2018 The mkcert Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

// The tests in this file compare this fork with FiloSottile/mkcert, which it
// replaces. They run when MKCERT_UPSTREAM_BIN names an upstream binary.

func upstreamBin(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("MKCERT_UPSTREAM_BIN")
	if bin == "" {
		t.Skip("MKCERT_UPSTREAM_BIN is not set")
	}
	return bin
}

// usageChanges are this fork's deliberate changes to upstream v1.4.4's usage
// text, as old and new strings.
var usageChanges = []struct{ old, new string }{
	// -csr works with -client (upstream FiloSottile/mkcert#631).
	{"except -install and -cert-file.", "except -install, -client and -cert-file."},
}

func TestCompatUsage(t *testing.T) {
	upstream := upstreamBin(t)
	for _, args := range [][]string{nil, {"-help"}} {
		want := mustRun(t, upstream, t.TempDir(), isolated(t.TempDir()), args...)
		for _, change := range usageChanges {
			if strings.Join(args, " ") == "-help" {
				require.Contains(t, want, change.old)
			}
			want = strings.ReplaceAll(want, change.old, change.new)
		}
		got := mustRun(t, forkBin, t.TempDir(), isolated(t.TempDir()), args...)
		require.Equal(t, want, got, "mkcert %s", strings.Join(args, " "))
	}
}

func TestCompatCAROOT(t *testing.T) {
	upstream := upstreamBin(t)
	envs := map[string][]string{"from $CAROOT": isolated(t.TempDir())}
	envs["default"], _ = defaultCAROOTEnv(t)
	for name, env := range envs {
		t.Run(name, func(t *testing.T) {
			want := mustRun(t, upstream, t.TempDir(), env, "-CAROOT")
			got := mustRun(t, forkBin, t.TempDir(), env, "-CAROOT")
			require.Equal(t, want, got)
		})
	}
}

func fileHash(t *testing.T, path string) [32]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return sha256.Sum256(data)
}

// TestCompatSharedCA checks that each tool issues certificates from a CA the
// other one created, without changing that CA.
func TestCompatSharedCA(t *testing.T) {
	bins := map[string]string{"upstream": upstreamBin(t), "fork": forkBin}
	for _, creator := range []string{"upstream", "fork"} {
		for _, issuer := range []string{"upstream", "fork"} {
			t.Run(creator+" CA, "+issuer+" certificate", func(t *testing.T) {
				caroot, work := t.TempDir(), t.TempDir()
				mustRun(t, bins[creator], work, isolated(caroot), "first.test")
				caHash := fileHash(t, filepath.Join(caroot, rootName))
				keyHash := fileHash(t, filepath.Join(caroot, rootKeyName))

				mustRun(t, bins[issuer], work, isolated(caroot), "example.test")
				requireChainsTo(t, readCert(t, filepath.Join(work, "example.test.pem")), caroot)
				require.Equal(t, caHash, fileHash(t, filepath.Join(caroot, rootName)))
				require.Equal(t, keyHash, fileHash(t, filepath.Join(caroot, rootKeyName)))
			})
		}
	}
}

// certSummary holds the fields of a certificate that must not differ between
// the two tools. Serial numbers, keys and dates do.
type certSummary struct {
	Subject, Issuer    string
	DNSNames, Emails   []string
	IPs, URIs          []string
	KeyUsage           x509.KeyUsage
	ExtKeyUsage        []x509.ExtKeyUsage
	IsCA               bool
	MaxPathLenZero     bool
	PublicKeyAlgorithm x509.PublicKeyAlgorithm
	KeySize            string
	SignatureAlgorithm x509.SignatureAlgorithm
	Validity           time.Duration
	HasSubjectKeyID    bool
	HasAuthorityKeyID  bool
}

func summarize(cert *x509.Certificate) certSummary {
	s := certSummary{
		Subject:            nameWithoutSerial(cert.Subject),
		Issuer:             nameWithoutSerial(cert.Issuer),
		DNSNames:           cert.DNSNames,
		Emails:             cert.EmailAddresses,
		KeyUsage:           cert.KeyUsage,
		ExtKeyUsage:        cert.ExtKeyUsage,
		IsCA:               cert.IsCA,
		MaxPathLenZero:     cert.MaxPathLenZero,
		PublicKeyAlgorithm: cert.PublicKeyAlgorithm,
		SignatureAlgorithm: cert.SignatureAlgorithm,
		Validity:           cert.NotAfter.Sub(cert.NotBefore).Round(time.Hour),
		HasSubjectKeyID:    len(cert.SubjectKeyId) > 0,
		HasAuthorityKeyID:  len(cert.AuthorityKeyId) > 0,
	}
	for _, ip := range cert.IPAddresses {
		s.IPs = append(s.IPs, ip.String())
	}
	for _, u := range cert.URIs {
		s.URIs = append(s.URIs, u.String())
	}
	switch pub := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		s.KeySize = fmt.Sprintf("RSA %d", pub.N.BitLen())
	case *ecdsa.PublicKey:
		s.KeySize = pub.Curve.Params().Name
	}
	return s
}

func nameWithoutSerial(n pkix.Name) string {
	n.SerialNumber = ""
	return n.String()
}

// summarizeDir reads every file mkcert wrote in dir.
func summarizeDir(t *testing.T, dir string) map[string]any {
	t.Helper()
	out := map[string]any{}
	for _, name := range listFiles(t, dir) {
		path := filepath.Join(dir, name)
		switch {
		case strings.HasSuffix(name, ".csr"):
		case strings.HasSuffix(name, ".p12") || strings.HasSuffix(name, ".pfx"):
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			_, cert, caCerts, err := pkcs12.DecodeChain(data, "changeit")
			require.NoError(t, err)
			info, err := os.Stat(path)
			require.NoError(t, err)
			out[name] = []any{summarize(cert), len(caCerts), info.Mode().Perm()}
		default:
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			var kinds []string
			for _, kind := range []string{"CERTIFICATE", "PRIVATE KEY"} {
				if strings.Contains(string(data), "-----BEGIN "+kind+"-----") {
					kinds = append(kinds, kind)
				}
			}
			entry := []any{kinds}
			if strings.Contains(string(data), "-----BEGIN CERTIFICATE-----") {
				entry = append(entry, summarize(readCert(t, path)))
			}
			if info, err := os.Stat(path); err == nil {
				entry = append(entry, info.Mode().Perm())
			}
			out[name] = entry
		}
	}
	return out
}

// applyKnownDifferences checks this fork's deliberate changes from upstream
// v1.4.4 in the summaries of the files each tool wrote, then copies the
// fork's value to upstream's so the rest still has to match.
func applyKnownDifferences(t *testing.T, upstream, fork map[string]any) {
	t.Helper()
	for name, entry := range fork {
		if !strings.HasSuffix(name, ".p12") && !strings.HasSuffix(name, ".pfx") {
			continue
		}
		upstreamEntry, ok := upstream[name].([]any)
		if !ok || runtime.GOOS == "windows" {
			continue
		}
		// A PKCS#12 file holds the private key, so this fork writes it
		// readable only by its owner (upstream FiloSottile/mkcert#685).
		require.Equal(t, os.FileMode(0644), upstreamEntry[2], "upstream mode of %s", name)
		require.Equal(t, os.FileMode(0600), entry.([]any)[2], "fork mode of %s", name)
		upstreamEntry[2] = entry.([]any)[2]
	}
}

// TestCompatOutput runs both tools with the same arguments and the same CA,
// and compares the files they write, apart from applyKnownDifferences.
func TestCompatOutput(t *testing.T) {
	upstream := upstreamBin(t)
	caroot := t.TempDir()
	mustRun(t, upstream, t.TempDir(), isolated(caroot), "first.test")

	tests := [][]string{
		{"example.test"},
		{"example.test", "*.example.test", "localhost", "127.0.0.1", "::1", "user@example.test", "https://example.test/path"},
		{"*.example.test"},
		{"-client", "example.test"},
		{"-client", "user@example.test"},
		{"-ecdsa", "example.test"},
		{"-pkcs12", "example.test", "localhost"},
		{"-pkcs12", "-p12-file", "custom.pfx", "example.test"},
		{"-cert-file", "both.pem", "-key-file", "both.pem", "example.test"},
		{"-cert-file", "c.pem", "-key-file", "k.pem", "example.test"},
		{"-csr", "req.csr"},
	}
	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			dirs := map[string]string{"upstream": t.TempDir(), "fork": t.TempDir()}
			bins := map[string]string{"upstream": upstream, "fork": forkBin}
			summaries := map[string]map[string]any{}
			for name, dir := range dirs {
				if strings.Contains(strings.Join(args, " "), "req.csr") {
					writeCSR(t, filepath.Join(dir, "req.csr"), &x509.CertificateRequest{
						Subject:  pkix.Name{CommonName: "csr.example.test"},
						DNSNames: []string{"csr.example.test", "alt.example.test"},
					})
				}
				out, err := run(t, bins[name], dir, isolated(caroot), args...)
				summaries[name] = map[string]any{"error": err != nil, "files": summarizeDir(t, dir)}
				if err != nil {
					summaries[name]["output"] = out
				}
			}
			applyKnownDifferences(t, summaries["upstream"]["files"].(map[string]any), summaries["fork"]["files"].(map[string]any))
			require.Equal(t, summaries["upstream"], summaries["fork"])
		})
	}

	ca := readCert(t, filepath.Join(caroot, rootName))
	forkCAroot := t.TempDir()
	mustRun(t, forkBin, t.TempDir(), isolated(forkCAroot), "first.test")
	require.Equal(t, summarize(ca), summarize(readCert(t, filepath.Join(forkCAroot, rootName))))
	require.Equal(t, listFiles(t, caroot), listFiles(t, forkCAroot))
}

// TestCompatCSRWithClient checks a deliberate difference: upstream v1.4.4
// refuses -csr with -client, and this fork accepts it (upstream
// FiloSottile/mkcert#631).
func TestCompatCSRWithClient(t *testing.T) {
	upstream := upstreamBin(t)
	caroot, work := t.TempDir(), t.TempDir()
	writeCSR(t, filepath.Join(work, "req.csr"), &x509.CertificateRequest{
		Subject:  pkix.Name{CommonName: "csr.example.test"},
		DNSNames: []string{"csr.example.test"},
	})

	out, err := run(t, upstream, work, isolated(caroot), "-client", "-csr", "req.csr")
	require.Error(t, err, out)
	require.Contains(t, out, "can only combine -csr with -install and -cert-file")

	mustRun(t, forkBin, work, isolated(caroot), "-client", "-csr", "req.csr")
	cert := readCert(t, filepath.Join(work, "csr.example.test-client.pem"))
	require.Equal(t, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}, cert.ExtKeyUsage)
}

// installEnv returns the environment for the install tests, or skips them.
// They change this machine's trust stores, so they only run when asked to.
func installEnv(t *testing.T, caroot string) []string {
	t.Helper()
	if os.Getenv("MKCERT_TEST_INSTALL") != "1" {
		t.Skip("MKCERT_TEST_INSTALL is not 1")
	}
	stores := os.Getenv("MKCERT_TEST_STORES")
	if stores == "" {
		stores = "system"
	}
	return []string{"CAROOT=" + caroot, "TRUST_STORES=" + stores}
}

// TestCompatInstall checks that a CA one tool installs is found, and can be
// uninstalled, by the other.
func TestCompatInstall(t *testing.T) {
	bins := map[string]string{"upstream": upstreamBin(t), "fork": forkBin}
	for _, installer := range []string{"upstream", "fork"} {
		other := map[string]string{"upstream": "fork", "fork": "upstream"}[installer]
		t.Run("installed by "+installer, func(t *testing.T) {
			caroot, work := t.TempDir(), t.TempDir()
			env := installEnv(t, caroot)
			t.Cleanup(func() {
				_, _ = run(t, bins["upstream"], work, env, "-uninstall")
			})

			out := mustRun(t, bins[installer], work, env, "-install")
			require.NotContains(t, out, "Warning", out)
			out = mustRun(t, bins[other], work, env, "example.test")
			require.NotContains(t, out, "is not installed", "%s doesn't see the CA %s installed:\n%s", other, installer, out)

			mustRun(t, bins[other], work, env, "-uninstall")
			out = mustRun(t, bins[installer], work, env, "example.test")
			require.Contains(t, out, "is not installed", "%s didn't uninstall the CA %s installed:\n%s", other, installer, out)
		})
	}
}

// TestCompatCAKeyFormats checks a deliberate difference: upstream v1.4.4
// reads only PKCS#8 CA keys, and this fork also reads PKCS#1 and SEC1 keys
// (upstream FiloSottile/mkcert#635).
func TestCompatCAKeyFormats(t *testing.T) {
	upstream := upstreamBin(t)
	caroot, work := t.TempDir(), t.TempDir()
	mustRun(t, forkBin, work, isolated(caroot), "first.test")
	convertCAKey(t, caroot)

	out, err := run(t, upstream, work, isolated(caroot), "example.test")
	require.Error(t, err, out)
	require.Contains(t, out, "failed to read the CA key: unexpected content")
	mustRun(t, forkBin, work, isolated(caroot), "example.test")
}
