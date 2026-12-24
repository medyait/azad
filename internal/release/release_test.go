package release

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func newKey(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der), priv
}

func TestVerify(t *testing.T) {
	line, priv := newKey(t)
	other, otherPriv := newKey(t)
	sums := []byte("aa  azad_linux_amd64.tar.gz\n")
	sig := ed25519.Sign(priv, Message("v2.9.0", sums))
	if err := Verify([]string{line}, "v2.9.0", sums, sig); err != nil {
		t.Fatal(err)
	}
	if err := Verify([]string{other, line}, "v2.9.0", sums, sig); err != nil {
		t.Fatalf("second key: %v", err)
	}
	for name, err := range map[string]error{
		"old release under a new number": Verify([]string{line}, "v3.0.0", sums, sig),
		"changed list":                   Verify([]string{line}, "v2.9.0", []byte("bb  azad_linux_amd64.tar.gz\n"), sig),
		"other key":                      Verify([]string{line}, "v2.9.0", sums, ed25519.Sign(otherPriv, Message("v2.9.0", sums))),
		"no signature":                   Verify([]string{line}, "v2.9.0", sums, nil),
		"no key":                         Verify(nil, "v2.9.0", sums, sig),
		"damaged key":                    Verify([]string{"not-a-key"}, "v2.9.0", sums, sig),
	} {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// The installer runs before any azad exists on a server, so it carries its own copy of the keys.
func TestInstallerHasTheSameKeys(t *testing.T) {
	sh, err := os.ReadFile("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^RELEASE_KEYS="([^"]*)"`).FindSubmatch(sh)
	if m == nil {
		t.Fatal("install.sh has no RELEASE_KEYS line")
	}
	if got, want := strings.Join(strings.Fields(string(m[1])), " "), strings.Join(Embedded(), " "); got != want {
		t.Fatalf("install.sh has %q, release.pub has %q", got, want)
	}
	for _, l := range Embedded() {
		if _, err := Key(l); err != nil {
			t.Fatalf("release.pub line %q: %v", l, err)
		}
	}
}

// The signing script (openssl) and the installer's check (openssl) must agree with Verify (Go).
func TestScriptsAgreeWithGo(t *testing.T) {
	for _, tool := range []string{"bash", "openssl", "git", "curl"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not here")
		}
	}
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	run := func(wd string, env []string, name string, args ...string) (string, error) {
		c := exec.Command(name, args...)
		c.Dir, c.Env = wd, append(os.Environ(), env...)
		out, err := c.CombinedOutput()
		return string(out), err
	}
	must := func(wd string, name string, args ...string) {
		t.Helper()
		if out, err := run(wd, nil, name, args...); err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
	}
	for _, f := range []string{"scripts/sign-release.sh", "install.sh"} {
		b, err := os.ReadFile("../../" + f)
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(repo, f)
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		if err := os.WriteFile(dst, b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	pubFile := filepath.Join(repo, "internal/release/release.pub")
	_ = os.MkdirAll(filepath.Dir(pubFile), 0o755)
	_ = os.WriteFile(pubFile, []byte("# keys\n"), 0o644)
	origin := filepath.Join(dir, "origin.git")
	must(dir, "git", "init", "-q", "--bare", origin)
	must(repo, "git", "init", "-q")
	must(repo, "git", "add", "-A")
	must(repo, "git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "x")
	must(repo, "git", "tag", "v9.9.9")
	must(repo, "git", "remote", "add", "origin", origin)
	must(repo, "git", "push", "-q", "origin", "v9.9.9")

	// keygen asks for a passphrase on a terminal; the test makes the key itself and runs the rest of keygen's work.
	key := filepath.Join(dir, "k.pem")
	must(dir, "openssl", "genpkey", "-algorithm", "ed25519", "-out", key)
	out, err := run(dir, nil, "openssl", "pkey", "-in", key, "-pubout")
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Split(strings.TrimSpace(out), "\n")[1]
	_ = os.WriteFile(pubFile, []byte("# keys\n"+line+"\n"), 0o644)

	sums := []byte("0123  azad_linux_amd64.tar.gz\n")
	_ = os.MkdirAll(filepath.Join(dir, "rel/v9.9.9"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "rel/v9.9.9/checksums.txt"), sums, 0o644)
	// a gh that cannot reach GitHub: the script then leaves the signature in the repository folder
	bin := filepath.Join(dir, "bin")
	_ = os.MkdirAll(bin, 0o755)
	_ = os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	env := []string{"AZAD_SIGN_KEY=" + key, "AZAD_RELEASE_BASE=file://" + dir + "/rel", "AZAD_REPO=o/r", "PATH=" + bin + ":" + os.Getenv("PATH")}
	if out, err := run(repo, env, "bash", "scripts/sign-release.sh", "sign", "v9.9.9"); err != nil {
		t.Fatalf("sign: %v\n%s", err, out)
	}
	sig, err := os.ReadFile(filepath.Join(repo, "checksums.txt.sig"))
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify([]string{line}, "v9.9.9", sums, sig); err != nil {
		t.Fatalf("Go refuses the script's signature: %v", err)
	}

	sh, _ := os.ReadFile("../../install.sh")
	s := string(sh)
	fn := s[strings.Index(s, "# >>> release-signature"):strings.Index(s, "# <<< release-signature")]
	check := func(tag string) error {
		script := "set -Eeuo pipefail\nINSTALL_DIR=/nonexistent\nRELEASE_KEYS=\"$1\"\n" + fn + "\nverify_release \"$2\" \"$3\" \"$4\"\n"
		_, err := run(dir, nil, "bash", "-c", script, "x", line, tag, filepath.Join(dir, "rel/v9.9.9/checksums.txt"), filepath.Join(repo, "checksums.txt.sig"))
		return err
	}
	if err := check("v9.9.9"); err != nil {
		t.Fatalf("install.sh refuses a good signature: %v", err)
	}
	if check("v10.0.0") == nil {
		t.Fatal("install.sh accepted the signature of another tag")
	}

	// a tag that was moved on the server is not signed
	must(repo, "git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "y", "--allow-empty")
	must(repo, "git", "push", "-q", "-f", "origin", "HEAD:refs/tags/v9.9.9")
	if out, err := run(repo, env, "bash", "scripts/sign-release.sh", "sign", "v9.9.9"); err == nil {
		t.Fatalf("a moved tag was signed:\n%s", out)
	}
}
