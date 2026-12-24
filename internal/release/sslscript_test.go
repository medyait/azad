package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runSSL runs "azad ssl" with a stand-in acme.sh whose --issue exits with issueRC.
func runSSL(t *testing.T, issueRC string, haveCert bool) (calls string, installed bool, err error) {
	t.Helper()
	bash, lookErr := exec.LookPath("bash")
	if lookErr != nil {
		t.Skip("no bash")
	}
	d := t.TempDir()
	write := func(path, body string) {
		full := filepath.Join(d, path)
		if e := os.MkdirAll(filepath.Dir(full), 0o700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(full, []byte(body), 0o700); e != nil {
			t.Fatal(e)
		}
	}
	src, e := os.ReadFile("../../azad.sh")
	if e != nil {
		t.Fatal(e)
	}
	script := strings.NewReplacer(
		"INSTALL_DIR=/usr/local/azad", "INSTALL_DIR="+d+"/inst",
		"DATA_DIR=/etc/azad", "DATA_DIR="+d+"/data",
	).Replace(strings.ReplaceAll(string(src), "\r\n", "\n"))
	write("azad.sh", script)
	write("data/acme.log", "")
	write("inst/azad", "#!/bin/sh\nexit 0\n")
	write("path/id", "#!/bin/sh\necho 0\n")
	write("path/curl", "#!/bin/sh\nexit 1\n")
	write("path/systemctl", "#!/bin/sh\nexit 0\n")
	write("home/.acme.sh/acme.sh", `#!/bin/sh
echo "$*" >> "$HOME/calls"
for a in "$@"; do
  [ "$a" = --issue ] && exit `+issueRC+`
  if [ "$a" = --install-cert ]; then
    while [ $# -gt 0 ]; do
      case "$1" in --fullchain-file|--key-file) echo new > "$2";; esac
      shift
    done
  fi
done
exit 0
`)
	if haveCert {
		write("home/.acme.sh/sub.example.com_ecc/fullchain.cer", "old\n")
	}
	cmd := exec.Command(bash, d+"/azad.sh", "ssl", "--domain", "sub.example.com", "--sub", "--cf-token", "test", "--no-restart")
	cmd.Env = append(os.Environ(), "HOME="+d+"/home", "PATH="+d+"/path"+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	b, _ := os.ReadFile(d + "/home/calls")
	_, statErr := os.Stat(d + "/data/cert/sub-privkey.pem")
	if err != nil {
		t.Logf("%s", out)
	}
	return string(b), statErr == nil, err
}

func TestSSLScript(t *testing.T) {
	// acme.sh refuses a new ec-256 key without --force, which broke "azad ssl" on fresh issues.
	calls, installed, err := runSSL(t, "0", false)
	if err != nil || !installed || !strings.Contains(calls, "--keylength ec-384") {
		t.Fatalf("fresh issue: err=%v installed=%v calls=%s", err, installed, calls)
	}
	if _, installed, err := runSSL(t, "2", true); err != nil || !installed {
		t.Fatalf("certificate not due yet: err=%v installed=%v", err, installed)
	}
	// A failed renewal can leave a new key beside the old certificate: installing that pair would take TLS down.
	calls, installed, err = runSSL(t, "1", true)
	if err == nil || installed || strings.Contains(calls, "--install-cert") {
		t.Fatalf("failed renewal must install nothing: err=%v installed=%v calls=%s", err, installed, calls)
	}
	if _, installed, err := runSSL(t, "1", false); err == nil || installed {
		t.Fatalf("failed first issue: err=%v installed=%v", err, installed)
	}
	if _, installed, err := runSSL(t, "2", false); err == nil || installed {
		t.Fatalf("skip with no certificate: err=%v installed=%v", err, installed)
	}
}
