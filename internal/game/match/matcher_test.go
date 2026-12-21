package match

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/palemoky/fight-the-landlord/internal/bot"
	"github.com/palemoky/fight-the-landlord/internal/config"
	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/codec"
	"github.com/palemoky/fight-the-landlord/internal/testutil"
	"github.com/palemoky/fight-the-landlord/internal/types"
)

func TestMatcher_QueueOps(t *testing.T) {
	// As long as we keep queue size < 3, it won't call CreateRoom.
	matcher := NewMatcher(MatcherDeps{}) // nil dependencies for testing

	c1 := &testutil.SimpleClient{ID: "p1", Name: "Player1"}
	c2 := &testutil.SimpleClient{ID: "p2", Name: "Player2"}

	// Add c1
	matcher.AddToQueue(c1)
	assert.Equal(t, 1, matcher.GetQueueLength())

	// Add c1 again (should be ignored)
	matcher.AddToQueue(c1)
	assert.Equal(t, 1, matcher.GetQueueLength())

	// Add c2
	matcher.AddToQueue(c2)
	assert.Equal(t, 2, matcher.GetQueueLength())

	// Remove c1
	assert.True(t, matcher.RemoveFromQueue(c1))
	assert.Equal(t, 1, matcher.GetQueueLength())

	// Remove c1 again (should be no-op)
	assert.False(t, matcher.RemoveFromQueue(c1))
	assert.Equal(t, 1, matcher.GetQueueLength())

	assert.Len(t, matcher.queue, 1)
	assert.Equal(t, "p2", matcher.queue[0].GetID())
	// Remove c2
	assert.True(t, matcher.RemoveFromQueue(c2))
	assert.Equal(t, 0, matcher.GetQueueLength())
}

func recordingMatcher() (*Matcher, <-chan []types.ClientInterface) {
	groups := make(chan []types.ClientInterface, 3)
	m := NewMatcher(MatcherDeps{
		BotConfig: config.BotConfig{Enabled: true, BotFillTimeout: 15},
		BotEngine: bot.NewHeuristicEngine(),
		WithClients: func(players []types.ClientInterface, _ func()) bool {
			if len(players) == 3 {
				groups <- players
			}
			return false
		},
	})
	return m, groups
}

func TestQuickMatchBotChoice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, groups := recordingMatcher()
		defer m.Stop()
		a := testutil.NewSimpleClient("a", "a")
		b := testutil.NewSimpleClient("b", "b")
		m.AddToQueue(a)
		time.Sleep(59 * time.Second)
		assert.Empty(t, a.Messages)
		assert.False(t, m.ChooseBotFill(a, true))
		m.AddToQueue(b)
		time.Sleep(time.Second)
		synctest.Wait()
		status, err := codec.ParsePayload[protocol.BotFillStatusPayload](a.Messages[0])
		assert.NoError(t, err)
		assert.Equal(t, int64(15000), status.Deadline-status.ServerTime)
		assert.True(t, m.ChooseBotFill(a, false))
		time.Sleep(73 * time.Second)
		synctest.Wait()
		assert.Empty(t, groups)
		assert.Len(t, b.Messages, 1)
		time.Sleep(time.Second)
		synctest.Wait()
		group := <-groups
		assert.Equal(t, "b", group[0].GetID())
		assert.True(t, group[1].IsBot() && group[2].IsBot())
		assert.True(t, m.IsMatching("a"))
		assert.Len(t, a.Messages, 2)
		assert.True(t, m.ChooseBotFill(a, true))
		synctest.Wait()
		assert.Equal(t, "a", (<-groups)[0].GetID())
		m.AddToQueue(a)
		assert.False(t, m.ChooseBotFill(a, true))
		time.Sleep(time.Minute)
		synctest.Wait()
		assert.True(t, m.ChooseBotFill(a, true))
		time.Sleep(15 * time.Second)
		synctest.Wait()
		assert.Len(t, groups, 1)
	})
}

func TestHumanMatchStopsCountdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, groups := recordingMatcher()
		defer m.Stop()
		a := testutil.NewSimpleClient("a", "a")
		b := testutil.NewSimpleClient("b", "b")
		m.AddToQueue(a)
		m.AddToQueue(b)
		time.Sleep(74 * time.Second)
		assert.True(t, m.ChooseBotFill(a, false))
		assert.True(t, m.RemoveFromQueue(b))
		m.AddToQueue(b)
		assert.False(t, m.ChooseBotFill(b, true))
		time.Sleep(74 * time.Second)
		m.AddToQueue(testutil.NewSimpleClient("c", "c"))
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		assert.Len(t, groups, 1)
		for _, player := range <-groups {
			assert.False(t, player.IsBot())
		}
		assert.Len(t, b.Messages, 2)
	})
}

func TestMatchRemainderAndDisconnectedSeat(t *testing.T) {
	batch := make(chan []types.ClientInterface, 1)
	release := make(chan struct{})
	m := NewMatcher(MatcherDeps{
		BotConfig: config.BotConfig{Enabled: true, BotFillTimeout: 600},
		BotEngine: bot.NewHeuristicEngine(),
		WithClients: func(players []types.ClientInterface, create func()) bool {
			if len(players) == 3 {
				batch <- players
				<-release
				return false
			}
			if players[0].GetID() == "a" {
				return false
			}
			create()
			return true
		},
	})
	for _, id := range []string{"a", "b", "c", "d"} {
		m.queue = append(m.queue, &queueEntry{ClientInterface: testutil.NewSimpleClient(id, id), next: time.Now().Add(time.Minute)})
	}
	t.Cleanup(m.Stop)
	m.mu.Lock()
	backing := m.queue
	m.tryMatch()
	assert.NotNil(t, m.queue[0].timer)
	assert.Nil(t, backing[3])
	assert.Equal(t, "d", backing[0].GetID())
	m.mu.Unlock()
	assert.True(t, m.RemoveFromQueue(backing[0].ClientInterface))
	close(release)
	select {
	case group := <-batch:
		assert.Equal(t, "a", group[0].GetID())
	case <-time.After(time.Second):
		t.Fatal("missing match")
	}
	assert.Eventually(t, func() bool { return m.GetQueueLength() == 2 }, time.Second, time.Millisecond)
	m.mu.Lock()
	defer m.mu.Unlock()
	assert.NotNil(t, m.queue[0].timer)
	assert.NotNil(t, m.queue[1].timer)
	assert.Equal(t, -1, m.queueIndexLocked("a"))
	assert.Equal(t, 0, m.queueIndexLocked("b"))
	assert.Equal(t, 1, m.queueIndexLocked("c"))
}
