// Copyright 2018 The mkcert Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// fakeJavaHome creates a JAVA_HOME whose bin/keytool is a shell script. It
// writes its environment to envFile, and fails the way keytool does when the
// keystore doesn't exist.
func fakeJavaHome(t *testing.T, withCacerts bool) (javaHome, envFile string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake keytool is a shell script")
	}
	javaHome = t.TempDir()
	envFile = filepath.Join(t.TempDir(), "keytool.env")
	require.NoError(t, os.MkdirAll(filepath.Join(javaHome, "bin"), 0755))
	script := `#!/bin/sh
env > '` + envFile + `'
while [ $# -gt 0 ]; do
  if [ "$1" = "-keystore" ] && [ ! -f "$2" ]; then
    echo "keytool error: java.lang.Exception: Keystore file does not exist: $2"
    exit 1
  fi
  shift
done
`
	require.NoError(t, os.WriteFile(filepath.Join(javaHome, "bin", "keytool"), []byte(script), 0755))
	if withCacerts {
		require.NoError(t, os.MkdirAll(filepath.Join(javaHome, "lib", "security"), 0755))
		require.NoError(t, os.WriteFile(filepath.Join(javaHome, "lib", "security", "cacerts"), nil, 0644))
	}
	return javaHome, envFile
}

// TestJavaWithoutCacerts checks that a JAVA_HOME without a cacerts keystore
// doesn't stop mkcert from issuing certificates (upstream
// FiloSottile/mkcert#622).
func TestJavaWithoutCacerts(t *testing.T) {
	javaHome, _ := fakeJavaHome(t, false)
	caroot, work := t.TempDir(), t.TempDir()
	env := []string{"CAROOT=" + caroot, "TRUST_STORES=java", "JAVA_HOME=" + javaHome}
	out := mustRun(t, forkBin, work, env, "example.test")
	require.Contains(t, out, "the local CA is not installed in the Java trust store")
	require.FileExists(t, filepath.Join(work, "example.test.pem"))
}

// TestJavaKeytoolEnvironment checks that keytool runs with UTF-8 output
// (upstream FiloSottile/mkcert#600) and the rest of mkcert's environment.
func TestJavaKeytoolEnvironment(t *testing.T) {
	javaHome, envFile := fakeJavaHome(t, true)
	caroot, work := t.TempDir(), t.TempDir()
	env := []string{"CAROOT=" + caroot, "TRUST_STORES=java", "JAVA_HOME=" + javaHome,
		"JAVA_TOOL_OPTIONS=-Xmx64m", "MKCERT_TEST_MARKER=kept"}
	mustRun(t, forkBin, work, env, "-install")

	data, err := os.ReadFile(envFile)
	require.NoError(t, err)
	// Look up only these two, so a failure doesn't print the environment,
	// which can hold credentials.
	got := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if name, value, ok := strings.Cut(line, "="); ok && (name == "JAVA_TOOL_OPTIONS" || name == "MKCERT_TEST_MARKER") {
			got[name] = value
		}
	}
	require.Equal(t, map[string]string{
		"JAVA_TOOL_OPTIONS":  "-Xmx64m -Dfile.encoding=UTF-8",
		"MKCERT_TEST_MARKER": "kept",
	}, got)
}

// TestUninstallJava checks what -uninstall says about Java's trust store, and
// that it also removes the entry that Debian's ca-certificates-java adds.
func TestUninstallJava(t *testing.T) {
	const (
		removed  = "The local CA is now uninstalled from Java's trust store!"
		notFound = "The local CA was not found in Java's trust store."
		still    = "Warning: the local CA is still in Java's trust store"
	)
	for _, tt := range []struct {
		name  string
		alias func(caName string) string // nil: the CA isn't in the keystore
		want  string
	}{
		{"mkcert's entry", func(ca string) string { return ca }, removed},
		{"Debian's entry", func(ca string) string {
			return "debian:" + strings.ReplaceAll(ca, " ", "_") + ".pem"
		}, removed},
		{"another entry", func(string) string { return "imported by hand" }, still},
		{"no entry", nil, notFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			javaHome, _ := fakeJavaHome(t, true)
			caroot, work := t.TempDir(), t.TempDir()
			mustRun(t, forkBin, work, []string{"CAROOT=" + caroot, "TRUST_STORES=none"}, "-install")

			// This keytool keeps one alias in a file, and lists the CA while
			// the file exists.
			entry := filepath.Join(t.TempDir(), "alias")
			if tt.alias != nil {
				require.NoError(t, os.WriteFile(entry, []byte(tt.alias(caNickname(t, caroot))), 0600))
			}
			fingerprint := sha256.Sum256(readCert(t, filepath.Join(caroot, rootName)).Raw)
			script := fmt.Sprintf(`#!/bin/sh
case "$1" in
-list)
  if [ -f '%[1]s' ]; then echo '%[2]X'; fi ;;
-delete)
  if [ "$(cat '%[1]s' 2>/dev/null)" != "$3" ]; then
    echo "keytool error: java.lang.Exception: Alias <$3> does not exist"
    exit 1
  fi
  rm '%[1]s' ;;
esac
`, entry, fingerprint)
			require.NoError(t, os.WriteFile(filepath.Join(javaHome, "bin", "keytool"), []byte(script), 0755))

			env := []string{"CAROOT=" + caroot, "TRUST_STORES=java", "JAVA_HOME=" + javaHome}
			out := mustRun(t, forkBin, work, env, "-uninstall")
			for _, line := range []string{removed, notFound, still} {
				if line == tt.want {
					require.Contains(t, out, line)
				} else {
					require.NotContains(t, out, line)
				}
			}
		})
	}
}

// fakeKeytool makes this test binary a keytool that can't write to its
// keystore. "listed" makes it list the CA with the fingerprint after it.
func fakeKeytool(mode string) {
	if slices.Contains(os.Args, "-list") {
		fmt.Println(strings.TrimPrefix(mode, "listed "))
		os.Exit(0)
	}
	fmt.Println("keytool error: java.io.FileNotFoundException: cacerts (Access is denied)")
	os.Exit(1)
}

// TestJavaReadOnlyOnWindows checks that mkcert says what to do when changing
// Java's trust store needs an administrator.
func TestJavaReadOnlyOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("elsewhere, mkcert uses sudo")
	}
	javaHome, caroot, work := t.TempDir(), t.TempDir(), t.TempDir()
	self, err := os.ReadFile(os.Args[0])
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(javaHome, "bin"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(javaHome, "bin", "keytool.exe"), self, 0755))
	cacerts := filepath.Join(javaHome, "lib", "security", "cacerts")
	require.NoError(t, os.MkdirAll(filepath.Dir(cacerts), 0755))
	require.NoError(t, os.WriteFile(cacerts, nil, 0644))
	mustRun(t, forkBin, work, []string{"CAROOT=" + caroot, "TRUST_STORES=none"}, "-install")
	fingerprint := sha256.Sum256(readCert(t, filepath.Join(caroot, rootName)).Raw)

	for flag, mode := range map[string]string{
		"-install":   "empty",
		"-uninstall": fmt.Sprintf("listed %X", fingerprint),
	} {
		env := []string{"CAROOT=" + caroot, "TRUST_STORES=java", "JAVA_HOME=" + javaHome, "MKCERT_FAKE_KEYTOOL=" + mode}
		out, err := run(t, forkBin, work, env, flag)
		require.Error(t, err, out)
		require.Contains(t, out, "you can't write to "+cacerts)
		require.Contains(t, out, `Run "mkcert `+flag+`" as administrator, with TRUST_STORES=java and CAROOT=`+caroot)
	}
}
