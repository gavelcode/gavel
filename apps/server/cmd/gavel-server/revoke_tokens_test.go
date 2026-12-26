package main

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/revokealltokens"
)

type scriptedRevoker struct {
	result revokealltokens.Result
	err    error
	asked  []revokealltokens.Command
}

func (s *scriptedRevoker) Execute(_ context.Context, command revokealltokens.Command) (revokealltokens.Result, error) {
	s.asked = append(s.asked, command)
	return s.result, s.err
}

const (
	revokeTenant = "55555555-5555-5555-5555-555555555555"
	revokeUser   = "44444444-4444-4444-4444-444444444444"
)

func TestRevokingTheTokensAsksTheUseCaseForThePersonOfTheTenantAndSaysHowMany(t *testing.T) {
	revoker := &scriptedRevoker{result: revokealltokens.Result{Revoked: 3}}
	var out bytes.Buffer

	err := revokeAll(context.Background(), &out, revoker, revokeTenant, revokeUser, time.Now())

	require.NoError(t, err)
	require.Len(t, revoker.asked, 1)
	assert.Equal(t, revokeTenant, revoker.asked[0].TenantID().String())
	assert.Equal(t, revokeUser, revoker.asked[0].UserID().String())
	assert.Contains(t, out.String(), "revoked 3 tokens")
}

func TestRevokingTheTokensSaysWhichOnesWereNotAndFails(t *testing.T) {
	revoker := &scriptedRevoker{
		result: revokealltokens.Result{Revoked: 2, NotRevoked: []revokealltokens.NotRevoked{{TokenID: "x", Name: "tok\x1b1"}}},
		err:    errors.New("store unavailable"),
	}
	var out bytes.Buffer

	err := revokeAll(context.Background(), &out, revoker, revokeTenant, revokeUser, time.Now())

	require.Error(t, err)
	assert.Contains(t, out.String(), "revoked 2 of 3 tokens")
	assert.Contains(t, out.String(), `not revoked: "tok\x1b1"`)
	assert.Contains(t, err.Error(), "store unavailable")
	assert.NotContains(t, out.String()+err.Error(), "\x1b")
}

func TestRevokingTheTokensFailsWhenTheUseCaseDoes(t *testing.T) {
	revoker := &scriptedRevoker{err: errors.New("no such person")}

	err := revokeAll(context.Background(), &bytes.Buffer{}, revoker, revokeTenant, revokeUser, time.Now())

	require.ErrorContains(t, err, "no such person")
}

func TestRevokingTheTokensRefusesWhatCannotIdentify(t *testing.T) {
	err := revokeAll(context.Background(), &bytes.Buffer{}, &scriptedRevoker{}, "", revokeUser, time.Now())

	require.ErrorIs(t, err, revokealltokens.ErrInvalidCommand)
}
