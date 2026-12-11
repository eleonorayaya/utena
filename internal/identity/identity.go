// Package identity signs and checks the token an agent sends as proof of who it is.
package identity

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
)

// Mode is what the server does with a call naming an agent whose token is not ok.
type Mode string

const (
	Log     Mode = "log"
	Enforce Mode = "enforce"
)

type Outcome string

const (
	OK      Outcome = "ok"
	Missing Outcome = "missing"
	Wrong   Outcome = "wrong"
)

const MinKeyLength = 32

type Signer struct{ key []byte }

func NewSigner(key string) *Signer { return &Signer{key: []byte(key)} }

// RandomKey is a key for a server that was given none (log mode only).
func RandomKey() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// Token is the proof that session SESSION belongs to agent AGENT of workspace WS. It holds no
// expiry: it stops verifying when the agent's session id changes or the agent is removed.
func (s *Signer) Token(ws, agent, session string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(ws + "." + agent + "|" + session))
	return hex.EncodeToString(m.Sum(nil))
}

// Check judges the token an agent presented against the session id the server holds for it.
func (s *Signer) Check(ws, agent, session, presented string) Outcome {
	if presented == "" {
		return Missing
	}
	if session == "" {
		return Wrong
	}
	if subtle.ConstantTimeCompare([]byte(s.Token(ws, agent, session)), []byte(presented)) == 1 {
		return OK
	}
	return Wrong
}
