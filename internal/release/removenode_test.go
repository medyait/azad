package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runRemoveNode runs the block of install.sh behind --remove-node with every path inside a temporary directory
// and systemctl replaced by a recorder.
func runRemoveNode(t *testing.T, root string, extra string) (string, error) {
	t.Helper()
	b, err := os.ReadFile("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	i, j := strings.Index(s, "# >>> remove-node"), strings.Index(s, "# <<< remove-node")
	if i < 0 || j < i {
		t.Fatal("the remove-node block is not marked in install.sh")
	}
	script := `set -euo pipefail
die() { echo "ERROR: $*"; exit 1; }
grn() { echo "$*"; }
systemctl() { echo "systemctl $*" >> "$ROOT/calls"; }
REMOVE_NODE=1 NODE_PANEL="" NODE_TOKEN="" UPDATE=0
INSTALL_DIR="$ROOT/usr" DATA_DIR="$ROOT/data" NODE_DIR="$ROOT/node" NODE_UNIT="$ROOT/azad-node.service"
` + extra + "\n" + s[i:j]
	cmd := exec.Command("bash", "-c", script)
	cmd.Env = append(os.Environ(), "ROOT="+root)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func exists(p ...string) bool {
	_, err := os.Stat(filepath.Join(p...))
	return err == nil
}

func nodeServer(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, f := range []string{"usr/azad", "usr.bak/azad", "node/agent.db", "azad-node.service", "other/keep"} {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRemoveNodeTakesTheNodeAndNothingElse(t *testing.T) {
	root := nodeServer(t)
	out, err := runRemoveNode(t, root, "")
	if err != nil {
		t.Fatal(err, out)
	}
	for _, f := range []string{"usr", "usr.bak", "node", "azad-node.service"} {
		if exists(root, f) {
			t.Fatalf("%s is still there", f)
		}
	}
	calls, _ := os.ReadFile(filepath.Join(root, "calls"))
	if !exists(root, "other/keep") || !strings.Contains(string(calls), "disable --now azad-node") {
		t.Fatalf("%s", calls)
	}
	// run again: nothing left to remove is an error, not a silent success
	if out, err := runRemoveNode(t, root, ""); err == nil || !strings.Contains(out, "no Azad node") {
		t.Fatal(out)
	}
}

func TestRemoveNodeRefusesAPanelServerAndMixedOptions(t *testing.T) {
	for name, tc := range map[string]struct{ extra, file string }{
		"panel":   {"", "data/azad.db"},
		"install": {`NODE_PANEL=https://p.example`, ""},
		"update":  {`UPDATE=1`, ""},
	} {
		root := nodeServer(t)
		if tc.file != "" {
			_ = os.MkdirAll(filepath.Join(root, "data"), 0o755)
			_ = os.WriteFile(filepath.Join(root, tc.file), []byte("x"), 0o600)
		}
		out, err := runRemoveNode(t, root, tc.extra)
		if err == nil || !exists(root, "usr/azad") || !exists(root, "node/agent.db") {
			t.Fatalf("%s: %v %s", name, err, out)
		}
	}
}
