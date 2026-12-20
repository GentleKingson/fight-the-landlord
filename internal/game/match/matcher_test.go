package match

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/palemoky/fight-the-landlord/internal/bot"
	"github.com/palemoky/fight-the-landlord/internal/config"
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
		m.queue = append(m.queue, testutil.NewSimpleClient(id, id))
	}
	t.Cleanup(m.Stop)
	m.mu.Lock()
	backing := m.queue
	m.tryMatch()
	assert.NotNil(t, m.botFillTimer)
	assert.Nil(t, backing[3])
	assert.Equal(t, "d", backing[0].GetID())
	m.mu.Unlock()
	assert.True(t, m.RemoveFromQueue(backing[0]))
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
	assert.NotNil(t, m.botFillTimer)
	assert.Equal(t, -1, m.queueIndexLocked("a"))
	assert.Equal(t, 0, m.queueIndexLocked("b"))
	assert.Equal(t, 1, m.queueIndexLocked("c"))
}
