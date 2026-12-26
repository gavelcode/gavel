package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
)

type scriptedRevoker struct {
	outcome map[string]error
	asked   []string
}

func (s *scriptedRevoker) Execute(_ context.Context, command revoketoken.Command) (revoketoken.Result, error) {
	s.asked = append(s.asked, command.TokenID().String())
	return revoketoken.Result{}, s.outcome[command.TokenID().String()]
}

func summaries(ids ...string) []listmytokens.TokenSummary {
	out := make([]listmytokens.TokenSummary, 0, len(ids))
	for index, id := range ids {
		out = append(out, listmytokens.TokenSummary{ID: id, Name: fmt.Sprintf("tok\x1b%d", index), Prefix: "gav_x"})
	}
	return out
}

const (
	firstToken  = "11111111-1111-1111-1111-111111111111"
	secondToken = "22222222-2222-2222-2222-222222222222"
	thirdToken  = "33333333-3333-3333-3333-333333333333"
	revokeUser  = "44444444-4444-4444-4444-444444444444"
)

func TestRevokingTheTokensGoesOnAfterOneFailsAndSaysWhichOnesWereNot(t *testing.T) {
	revoker := &scriptedRevoker{outcome: map[string]error{secondToken: errors.New("store unavailable")}}
	var out bytes.Buffer

	err := revokeAll(context.Background(), &out, revoker, revokeUser, summaries(firstToken, secondToken, thirdToken), time.Now())

	require.Error(t, err)
	assert.Equal(t, []string{firstToken, secondToken, thirdToken}, revoker.asked, "the third is still tried")
	assert.Contains(t, out.String(), "revoked 2 of 3 tokens")
	assert.Contains(t, out.String(), `not revoked: "tok\x1b1"`)
	assert.Contains(t, err.Error(), "store unavailable")
	assert.NotContains(t, out.String()+err.Error(), "\x1b")
}

func TestATokenSomebodyElseRevokedMeanwhileCountsAsDone(t *testing.T) {
	revoker := &scriptedRevoker{outcome: map[string]error{secondToken: fmt.Errorf("revoke token: %w", apitokenvo.ErrAlreadyRevoked)}}
	var out bytes.Buffer

	err := revokeAll(context.Background(), &out, revoker, revokeUser, summaries(firstToken, secondToken), time.Now())

	require.NoError(t, err)
	assert.Contains(t, out.String(), "revoked 2 tokens")
}
