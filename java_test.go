// Copyright 2018 The mkcert Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"runtime"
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
