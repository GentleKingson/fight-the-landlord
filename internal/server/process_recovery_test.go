package server

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/palemoky/fight-the-landlord/internal/bot"
	"github.com/palemoky/fight-the-landlord/internal/config"
	"github.com/palemoky/fight-the-landlord/internal/game/session"
	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/convert"
	"github.com/palemoky/fight-the-landlord/internal/storage"
)

// This subprocess is intentionally killed without cleanup to test crash recovery.
func TestRecoveryServerProcess(t *testing.T) {
	if os.Getenv("DDZ_RECOVERY_CHILD") != "1" {
		t.Skip("subprocess helper")
	}
	cfg := config.Default()
	cfg.SQLitePath = os.Getenv("DDZ_RECOVERY_DB")
	cfg.Game.BidTimeout, cfg.Game.TurnTimeout = 600, 600
	cfg.Security.RateLimit.MaxPerSecond, cfg.Security.RateLimit.MaxPerMinute = 1000, 10000
	s, err := NewServer(cfg)
	require.NoError(t, err)
	restored := s.handler.GameSessions()
	require.NoError(t, s.restoreGames(context.Background(), bot.NewHeuristicEngine()))
	require.ElementsMatch(t, restored, s.handler.GameSessions(), "repeat startup restoration must not replace running sessions")
	web := httptest.NewServer(s.routes())
	root, err := os.OpenRoot(os.Getenv("DDZ_RECOVERY_DIR"))
	require.NoError(t, err)
	defer root.Close()
	require.NoError(t, root.WriteFile("url", []byte(web.URL), 0o600))
	select {}
}

func startRecoveryProcess(t *testing.T, dbPath string) (url string, kill func()) {
	t.Helper()
	dir := t.TempDir()
	urlFile := filepath.Join(dir, "url")
	bin, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.Command(bin, "-test.run=^TestRecoveryServerProcess$")
	cmd.Env = append(os.Environ(), "DDZ_RECOVERY_CHILD=1", "DDZ_RECOVERY_DB="+dbPath, "DDZ_RECOVERY_DIR="+dir)
	logFile, err := os.Create(filepath.Join(dir, "server.log"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = logFile.Close() })
	cmd.Stdout, cmd.Stderr = logFile, logFile
	require.NoError(t, cmd.Start())
	var once sync.Once
	kill = func() { once.Do(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }) }
	t.Cleanup(kill)
	require.Eventually(t, func() bool { data, err := os.ReadFile(urlFile); url = string(data); return err == nil && url != "" }, 10*time.Second, 10*time.Millisecond)
	return url, kill
}

func TestProcessCrashSQLiteRestartAndBackupRecovery(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "game.sqlite")
	url, killServer := startRecoveryProcess(t, dbPath)
	first, cookies := dialIdentity(t, url, nil)
	identity := receivePayload[protocol.ReconnectedPayload](t, first, protocol.MsgReconnected)
	for range 2 {
		other, _ := dialIdentity(t, url, nil)
		receivePayload[protocol.ReconnectedPayload](t, other, protocol.MsgReconnected)
		sendIdentityMessage(t, other, protocol.MsgQuickMatch, nil)
	}
	sendIdentityMessage(t, first, protocol.MsgQuickMatch, nil)
	receivePayload[protocol.DealCardsPayload](t, first, protocol.MsgDealCards)
	store, err := storage.OpenSQLite(t.Context(), dbPath)
	require.NoError(t, err)
	records, err := store.LoadGames(context.Background())
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.NoError(t, store.Close())
	record := records[0]
	snapshot, err := session.DecodeSnapshot(record)
	require.NoError(t, err)
	var hand []protocol.CardInfo
	for _, p := range snapshot.Players {
		if p.ID == identity.PlayerID {
			hand = convert.CardsToInfos(p.Hand)
		}
	}
	checkRecovered := func(endpoint string) {
		conn, _ := dialIdentity(t, endpoint, cookies[0])
		got := receivePayload[protocol.ReconnectedPayload](t, conn, protocol.MsgReconnected)
		require.Equal(t, identity.PlayerID, got.PlayerID)
		require.Equal(t, record.RoomCode, got.RoomCode)
		require.NotNil(t, got.GameState)
		require.Equal(t, record.ID, got.GameState.GameID)
		require.Equal(t, hand, got.GameState.Hand)
		require.GreaterOrEqual(t, got.GameState.StateVersion, record.Revision)
	}
	killServer() // SIGKILL: no graceful shutdown and no disconnect checkpoint.
	url, killServer = startRecoveryProcess(t, dbPath)
	checkRecovered(url)
	killServer()
	url, killServer = startRecoveryProcess(t, dbPath)
	checkRecovered(url)
	backup := filepath.Join(t.TempDir(), "backup.sqlite")
	output, err := exec.Command("bash", "../../scripts/backup-sqlite.sh", dbPath, backup).CombinedOutput()
	require.NoError(t, err, "%s", output)
	killServer()
	data, err := os.ReadFile(backup)
	require.NoError(t, err)
	restoredDir := t.TempDir()
	root, err := os.OpenRoot(restoredDir)
	require.NoError(t, err)
	require.NoError(t, root.WriteFile("game.sqlite", data, 0o600))
	require.NoError(t, root.Close())
	restoredPath := filepath.Join(restoredDir, "game.sqlite")
	url, stopRecovered := startRecoveryProcess(t, restoredPath)
	checkRecovered(url)
	stopRecovered()
	url, _ = startRecoveryProcess(t, restoredPath)
	checkRecovered(url)
}
