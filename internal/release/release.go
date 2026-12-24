// Azad — MedyaIT · designed by Saeed

// Package release checks that a release was signed by the owner of the project.
//
// checksums.txt comes from the same GitHub account as the files it describes, so it only catches a broken
// download. The signature is made with a key that never goes to GitHub (scripts/sign-release.sh), so whoever
// takes over the account still cannot make an installed server or node accept their files.
package release

import (
	"bufio"
	"crypto/ed25519"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// SigName is the signature file next to checksums.txt on a release.
const SigName = "checksums.txt.sig"

//go:embed release.pub
var keyFile string

// Embedded are the key lines of this build. A line that cannot be read is kept, so Verify refuses: a damaged
// key file must never look like "no signing".
func Embedded() []string { return Lines(keyFile) }

// Lines returns the non-comment lines of a key file.
func Lines(file string) []string {
	var out []string
	sc := bufio.NewScanner(strings.NewReader(file))
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}

// Key reads one line: the base64 of the DER public key, which is the middle line of an OpenSSL PEM file.
func Key(line string) (ed25519.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(line)
	if err != nil {
		return nil, err
	}
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	p, ok := k.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("not an Ed25519 key")
	}
	return p, nil
}

// Message is what gets signed. The tag is part of it, so an old signed release cannot be put up again under a
// newer number.
func Message(tag string, sums []byte) []byte {
	return append([]byte("azad-release "+tag+"\n"), sums...)
}

// Verify succeeds when sig is a signature of this tag and checksum list by one of the keys.
func Verify(keys []string, tag string, sums, sig []byte) error {
	if len(keys) == 0 {
		return errors.New("no release key")
	}
	msg := Message(tag, sums)
	for _, line := range keys {
		p, err := Key(line)
		if err != nil {
			return fmt.Errorf("the release key of this build cannot be read: %w", err)
		}
		if len(sig) == ed25519.SignatureSize && ed25519.Verify(p, msg, sig) {
			return nil
		}
	}
	return fmt.Errorf("release %s is not signed with the project's key; nothing was installed", tag)
}
