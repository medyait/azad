// Azad — MedyaIT · designed by Saeed

package safelog

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"log"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"http: TLS handshake error from 5.120.33.7:51234: EOF":                 "http: TLS handshake error from [ip]:51234: EOF",
		"from [2a01:5ec0:1::7]:443: EOF":                                       "from [[ip]]:443: EOF",
		"blocking 2a01:5ec0:1::7.":                                             "blocking [ip].",
		"dial tcp 149.154.167.220:443: i/o timeout":                            "dial tcp [ip]:443: i/o timeout",
		"seen 5.120.33.7, 5.120.33.8":                                          "seen [ip], [ip]",
		"::ffff:5.120.33.7 blocked":                                            "[ip] blocked",
		"subscriptions listening on https://0.0.0.0:2083/sub/{id}":             "subscriptions listening on https://0.0.0.0:2083/sub/{id}",
		"2026/12/26 03:04:11 Xray 26.12.22 on 127.0.0.1:10085, node 10.0.0.12": "2026/12/26 03:04:11 Xray 26.12.22 on 127.0.0.1:10085, node 10.0.0.12",
		"order 12: face: bad: 3.5":                                             "order 12: face: bad: 3.5",
	} {
		if got := Clean(in); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
	var b strings.Builder
	log.New(New(&b), "", 0).Printf("%s is gone", "5.120.33.7")
	if b.String() != "[ip] is gone\n" {
		t.Errorf("through a logger: %q", b.String())
	}
}

// No log line may be given something that says who a customer is. The journal is what people paste into chats.
func TestNoLogLineNamesACustomer(t *testing.T) {
	bad := regexp.MustCompile(`(?i)\.(Email|TgUserID|TgUsername|Username|Note|SubID|UUID)\b|\bb\.Source\b|\bfrom\.ID\b|\b(email|tg|chat|username|subID)\b|clientIP|RemoteAddr`)
	root := filepath.Join("..", "..")
	n := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(x ast.Node) bool {
			c, ok := x.(*ast.CallExpr)
			if !ok {
				return true
			}
			s, ok := c.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := s.X.(*ast.Ident); !ok || id.Name != "log" {
				return true
			}
			n++
			for _, a := range c.Args {
				if _, lit := a.(*ast.BasicLit); lit {
					continue
				}
				var b strings.Builder
				_ = printer.Fprint(&b, fset, a)
				if bad.MatchString(b.String()) {
					t.Errorf("%s: a log line is given %s", fset.Position(c.Pos()), b.String())
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 50 {
		t.Fatalf("only %d log calls seen: the scan is broken", n)
	}
}
