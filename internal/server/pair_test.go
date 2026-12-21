package server

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/palemoky/fight-the-landlord/internal/storage"
)

func TestPairFirstJoinAndClaimReservation(t *testing.T) {
	var pairs pairRegistry
	source := &storage.GuestIdentity{ID: "A", DeviceID: "phone"}
	ticket, err := pairs.start(false, source, "", "desktop")
	require.NoError(t, err)
	owner := accountInput{ID: ticket.ID, Key: ticket.Key, Approve: true}
	_, err = pairs.access("pair/decision", owner, source, "desktop")
	require.Error(t, err)
	pairs.requests[ticket.ID].code = "000027"

	var workers sync.WaitGroup
	results := make(chan pairTicket, 8)
	for range cap(results) {
		workers.Go(func() {
			joined, err := pairs.join(accountInput{Code: "00 00 27"}, nil, "browser", "desktop")
			if err == nil {
				results <- joined
			}
		})
	}
	workers.Wait()
	close(results)
	require.Len(t, results, 1)
	winner := <-results
	claim := accountInput{ID: winner.ID, Key: winner.Key}
	_, err = pairs.access("pair/claim", claim, nil, "desktop")
	require.Error(t, err)
	_, err = pairs.access("pair/decision", owner, source, "desktop")
	require.NoError(t, err)
	_, err = pairs.access("pair/claim", claim, nil, "observer")
	require.Error(t, err)
	_, err = pairs.access("pair/claim", claim, nil, "desktop")
	require.NoError(t, err)
	_, err = pairs.access("pair/claim", claim, nil, "desktop")
	require.Error(t, err)
	_, err = pairs.access("pair/decision", claim, nil, "desktop")
	require.Error(t, err)

	pairs.finish(ticket.ID, "", context.DeadlineExceeded)
	_, err = pairs.access("pair/claim", claim, nil, "desktop")
	require.NoError(t, err)
	pairs.removeDevice("")
	pairs.finish(ticket.ID, "desktop", nil)
	_, err = pairs.access("pair/status", owner, source, "desktop")
	require.Error(t, err)
	_, err = pairs.access("pair/claim", claim, source, "desktop")
	require.Error(t, err)
	retry, err := pairs.access("pair/claim", claim, nil, "desktop")
	require.NoError(t, err)
	require.Equal(t, "desktop", retry.issuedDevice)
	pairs.removeDevice("desktop")
	pairs.finish(ticket.ID, "replacement", nil)
	require.Equal(t, retry.expires, pairs.requests[ticket.ID].expires)
	pairs.removeDevice("replacement")
	_, err = pairs.access("pair/claim", claim, nil, "desktop")
	require.Error(t, err)
}

func TestPairRefreshExpiryAndDenial(t *testing.T) {
	source := &storage.GuestIdentity{ID: "A", DeviceID: "phone"}
	desktop := &storage.GuestIdentity{ID: "B", DeviceID: "desktop"}
	for _, qr := range []bool{false, true} {
		var pairs pairRegistry
		starter, joiner := source, desktop
		if qr {
			starter, joiner = desktop, source
		}
		start := func() pairTicket {
			ticket, err := pairs.start(qr, starter, "browser", "desktop")
			require.NoError(t, err)
			require.Regexp(t, "^[a-f0-9]{32}$", ticket.ID)
			return ticket
		}
		join := func(ticket pairTicket) (pairTicket, error) {
			input := accountInput{Code: ticket.Code}
			if qr {
				input.ID = ticket.ID
			}
			return pairs.join(input, joiner, "browser", "desktop")
		}
		old := start()
		current := start()
		_, err := join(old)
		require.Error(t, err)
		pairs.requests[current.ID].expires = time.Now()
		_, err = join(current)
		require.Error(t, err)
		first := start()
		second, err := join(first)
		require.NoError(t, err)
		require.NotContains(t, pairs.requests, current.ID)
		if qr {
			first, second = second, first
		}
		owner := accountInput{ID: first.ID, Key: first.Key}
		claim := accountInput{ID: second.ID, Key: second.Key}
		_, err = pairs.access("pair/status", owner, desktop, "desktop")
		require.Error(t, err)
		_, err = pairs.access("pair/status", claim, nil, "desktop")
		require.Error(t, err)
		_, err = pairs.access("pair/decision", owner, source, "desktop")
		require.NoError(t, err)
		_, err = pairs.access("pair/status", claim, desktop, "desktop")
		require.Error(t, err)
	}
}

func TestPairRecoveryConfirmationBoundToDevice(t *testing.T) {
	var pairs pairRegistry
	user := &storage.GuestIdentity{ID: "A", DeviceID: "desktop"}
	req := &pairRequest{
		id: "prepare", claimBrowser: "desktop", claimKey: "private",
		claimDevice: user.DeviceID, newHash: recoveryDigest("ABC2-DEF3"),
		expires: time.Now().Add(time.Minute),
	}
	require.NoError(t, pairs.add(req))
	confirm := accountInput{ID: req.id, Key: req.claimKey}
	_, err := pairs.access("pair/claim", confirm, user, "desktop")
	require.Error(t, err)
	_, err = pairs.access("recovery/confirm", confirm, nil, "desktop")
	require.Error(t, err)
	_, err = pairs.access("recovery/confirm", confirm, user, "observer")
	require.Error(t, err)
	pending, err := pairs.access("recovery/confirm", confirm, user, "desktop")
	require.NoError(t, err)
	require.Equal(t, pending.newHash, recoveryDigest("  abc2 def3  "))
	pairs.finish(req.id, "", nil)
	_, err = pairs.access("recovery/confirm", confirm, user, "desktop")
	require.Error(t, err)
}

func TestPairGuessLimit(t *testing.T) {
	var pairs pairRegistry
	for range 5 {
		require.NoError(t, pairs.attempt("first"))
	}
	require.Error(t, pairs.attempt("first"))
	require.NoError(t, pairs.attempt("second"))
	pairs.clearAttempts("first")
	require.NoError(t, pairs.attempt("first"))
}
