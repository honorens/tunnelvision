package deploy

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// KnownHosts remembers the identity of servers, like ~/.ssh/known_hosts.
type KnownHosts struct {
	File string   // read and appended to
	Also []string // read only, may be missing
}

func (k KnownHosts) callback() (ssh.HostKeyCallback, error) {
	var files []string
	for _, f := range append([]string{k.File}, k.Also...) {
		if _, err := os.Stat(f); err == nil {
			files = append(files, f)
		}
	}
	return knownhosts.New(files...)
}

// keys returns the keys that are on record for a server.
func (k KnownHosts) keys(address string) ([]ssh.PublicKey, error) {
	check, err := k.callback()
	if err != nil {
		return nil, fmt.Errorf("known hosts: %w", err)
	}
	// Asking about a key that cannot match makes knownhosts list the expected ones.
	err = check(address, &net.TCPAddr{IP: net.IPv4zero}, noKey{})
	var mismatch *knownhosts.KeyError
	if !errors.As(err, &mismatch) {
		return nil, err
	}
	var keys []ssh.PublicKey
	for _, want := range mismatch.Want {
		keys = append(keys, want.Key)
	}
	return keys, nil
}

func (k KnownHosts) add(address string, key ssh.PublicKey) error {
	if err := os.MkdirAll(filepath.Dir(k.File), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(k.File, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, knownhosts.Line([]string{address}, key))
	return errors.Join(err, f.Close())
}

// preferredAlgorithms has the order of OpenSSH, so that people see the same fingerprint
// here, in ssh and in the control panel of their hosting provider.
var preferredAlgorithms = []string{
	ssh.KeyAlgoED25519,
	ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521,
	ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256,
}

// algorithms lists the signature algorithms that prove ownership of keys, or all without keys.
func algorithms(keys []ssh.PublicKey) []string {
	if len(keys) == 0 {
		return preferredAlgorithms
	}
	var algos []string
	for _, k := range keys {
		if k.Type() == ssh.KeyAlgoRSA {
			algos = append(algos, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256)
			continue
		}
		algos = append(algos, k.Type())
	}
	return algos
}

type noKey struct{}

func (noKey) Type() string                        { return "none" }
func (noKey) Marshal() []byte                     { return []byte("none") }
func (noKey) Verify([]byte, *ssh.Signature) error { return errors.New("not a key") }
