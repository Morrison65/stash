package manager

import (
	"context"
	"testing"
	"time"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/job"
)

// A plugin that asks Stash to scan a folder outside the library starts a
// scan of no paths. Such a scan changes nothing, so it must not tell the
// UI that the library changed: every open Stash tab resets its cache on
// that signal and cancels the queries it is still loading.
func TestScanOfPathsOutsideTheLibraryAnnouncesNothing(t *testing.T) {
	cfg := config.InitializeEmpty()
	instance = &Manager{Config: cfg}
	t.Cleanup(func() { instance = nil })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	subs := &subscriptionManager{}
	announcements := subs.subscribe(ctx)

	jobs := job.NewManager()
	defer jobs.Stop()
	finished := jobs.Subscribe(ctx)

	scan := &ScanJob{
		scanner:       &file.Scanner{},
		input:         ScanMetadataInput{Paths: []string{"/outside/the/library"}},
		subscriptions: subs,
	}
	id := jobs.AddInLane(ctx, job.LaneLibrary, "Scanning...", scan)

	waitForJobEnd(t, finished, id)

	select {
	case <-announcements:
		t.Fatal("a scan of no library paths announced a finished scan")
	default:
	}
}

func waitForJobEnd(t *testing.T, s *job.ManagerSubscription, id int) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case j := <-s.RemovedJob:
			if j.ID == id {
				return
			}
		case <-timeout:
			t.Fatal("scan job did not finish within 10 seconds")
		}
	}
}
