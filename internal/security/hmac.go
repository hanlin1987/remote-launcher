package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/local/remote-launcher/internal/model"
)

const replayWindow = 5 * time.Minute

type Verifier struct {
	secret []byte
	mu     sync.Mutex
	seen   map[string]time.Time
}

func New(secret string) *Verifier {
	return &Verifier{
		secret: []byte(secret),
		seen:   make(map[string]time.Time),
	}
}

func Sign(secret string, c model.Command) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonical(c)))
	return hex.EncodeToString(mac.Sum(nil))
}

func canonical(c model.Command) string {
	return fmt.Sprintf("%s|%s|%s|%d", c.Type, c.EntryID, c.Nonce, c.TS)
}

func (v *Verifier) Verify(c model.Command) error {
	now := time.Now()
	if c.TS <= 0 || now.Sub(time.Unix(c.TS, 0)) > replayWindow || time.Unix(c.TS, 0).Sub(now) > replayWindow {
		return errors.New("timestamp out of window")
	}
	want := Sign(string(v.secret), c)
	if !hmac.Equal([]byte(want), []byte(c.Sig)) {
		return errors.New("bad signature")
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	for k, t := range v.seen {
		if now.Sub(t) > replayWindow {
			delete(v.seen, k)
		}
	}
	if _, ok := v.seen[c.Nonce]; ok {
		return errors.New("replayed nonce")
	}
	v.seen[c.Nonce] = now
	return nil
}
