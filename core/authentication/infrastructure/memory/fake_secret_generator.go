package memory

import (
	"encoding/base64"
	"sync"
	"sync/atomic"

	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
)

type FakeSecretGenerator struct {
	mu sync.Mutex
	n  atomic.Uint64
}

var _ services.SecretGenerator = (*FakeSecretGenerator)(nil)

func NewFakeSecretGenerator() *FakeSecretGenerator { return &FakeSecretGenerator{} }

func (g *FakeSecretGenerator) NewSessionToken() (session.Token, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	raw := encodeFakeBody(g.n.Add(1))
	return session.NewToken(raw)
}

func (g *FakeSecretGenerator) NewAPITokenSecret() (apitoken.Secret, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	raw := "gav_" + encodeFakeBody(g.n.Add(1))
	return apitoken.NewSecret(raw)
}

const (
	fakeTokenLength = 32
	byteMask        = 0xff
)

func encodeFakeBody(n uint64) string {
	buf := make([]byte, fakeTokenLength)
	for i := range buf {
		buf[i] = byte((n + uint64(i)) & byteMask)
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}
