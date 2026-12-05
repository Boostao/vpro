package integration

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestScopedReadsRejectCancellationWithoutChangingData(t *testing.T) {
	t.Parallel()
	seedBytes, err := vprocore.SampleFiles.ReadFile("resources/Sample.db")
	if err != nil {
		t.Fatal(err)
	}
	service, state, original := vprotest.PoolFixture(t)
	before, err := os.ReadFile(state.ProjectPath)
	if err != nil || !bytes.Equal(before, seedBytes) {
		t.Fatal("initial GetPlot mutated project bytes", err)
	}
	vprotest.AssertNoWALSidecars(t, state.ProjectPath)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reads := []func() error{
		func() error { _, err := service.GetPlot(ctx, state.ContextID, original.PlotNumber); return err },
		func() error { _, err := service.GetHeaderCapabilities(ctx, state.ContextID); return err },
		func() error { _, err := service.GetChildCapabilities(ctx, state.ContextID, "Veg"); return err },
		func() error { _, err := service.ListVegRecords(ctx, state.ContextID, original.PlotNumber); return err },
		func() error {
			_, err := service.ListHumusRecords(ctx, state.ContextID, original.PlotNumber)
			return err
		},
		func() error {
			_, err := service.ListMineralRecords(ctx, state.ContextID, original.PlotNumber)
			return err
		},
		func() error {
			_, err := service.ListOtherRecords(ctx, state.ContextID, original.PlotNumber)
			return err
		},
		func() error {
			_, err := service.ListAuditEntries(ctx, state.ContextID, original.PlotNumber)
			return err
		},
	}
	for index, read := range reads {
		if err := read(); !errors.Is(err, context.Canceled) {
			t.Fatalf("read %d lost cancellation: %v", index, err)
		}
	}
	if _, err := service.GetPlot(context.Background(), state.ContextID, original.PlotNumber); err != nil {
		t.Fatal("valid retrieval failed after cancellation", err)
	}
	vprotest.AssertNoWALSidecars(t, state.ProjectPath)
	after, err := os.ReadFile(state.ProjectPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("cancelled reads changed project/audit bytes", err)
	}
}

func TestScopedReadCancellationWhileSwitchLeaseIsUnavailable(t *testing.T) {
	t.Parallel()
	service, state, original := vprotest.PoolFixture(t)
	service.Projects.OperationMu.Lock()
	defer service.Projects.OperationMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := service.GetPlot(ctx, state.ContextID, original.PlotNumber); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("queued read did not observe cancellation", err)
	}
	if time.Since(started) > time.Second {
		t.Fatal("cancelled read remained queued behind a switch")
	}
}

func TestScopedReadCancellationReleasesPoolWaitAndInterruptsSQLite(t *testing.T) {
	t.Parallel()
	service, state, original := vprotest.PoolFixture(t)
	db := service.Projects.Sqlite.ProjectReadDB
	if db == nil || service.Projects.Sqlite.ProjectDB != nil {
		t.Fatal("expected read-only project pool without writable pool")
	}
	maxOpen := db.Stats().MaxOpenConnections
	if maxOpen != 4 {
		t.Fatalf("expected MaxOpenConnections=4, got %d", maxOpen)
	}
	held := make([]*sql.Conn, 0, maxOpen)
	for range maxOpen {
		conn, err := db.Conn(context.Background())
		if err != nil {
			for _, h := range held {
				_ = h.Close()
			}
			t.Fatal(err)
		}
		held = append(held, conn)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	_, err := service.GetPlot(ctx, state.ContextID, original.PlotNumber)
	cancel()
	var closeErr error
	for _, h := range held {
		closeErr = errors.Join(closeErr, h.Close())
	}
	if !errors.Is(err, context.DeadlineExceeded) || closeErr != nil {
		t.Fatal("pool wait was not cancelled", err, closeErr)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = vprocore.WithContextPlotRequest(ctx, service, state.ContextID, func(plots *vprocore.PlotService) (int, error) {
		db, _, release, err := plots.GetActiveReadDB()
		if err != nil {
			return 0, err
		}
		defer release()
		var total int
		err = plots.ReadDB(db).QueryRow(`WITH RECURSIVE work(x) AS
			(SELECT 1 UNION ALL SELECT x+1 FROM work WHERE x<1000000000)
			SELECT sum(x) FROM work`).Scan(&total)
		return total, err
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("SQLite did not observe request cancellation", err)
	}
	if db.Stats().InUse != 0 || !service.Projects.OperationMu.TryLock() {
		t.Fatal("cancelled query retained its connection or operation lease")
	}
	service.Projects.OperationMu.Unlock()
	if _, err := service.GetPlot(context.Background(), state.ContextID, original.PlotNumber); err != nil {
		t.Fatal("subsequent valid scoped read failed", err)
	}
	vprotest.AssertNoWALSidecars(t, state.ProjectPath)
}
