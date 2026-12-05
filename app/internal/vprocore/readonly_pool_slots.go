package vprocore

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
)

type keySlotPool struct {
	key         SelectionKey
	generation  string
	rootDir     string
	dataset     SnapshotDataset
	desktopSel  DesktopSelection
	coreSupport map[string]string
	immutable   bool

	sem chan struct{}

	mu        sync.Mutex
	idle      []*SqliteContext
	inFlight  int
	waiters   int
	draining  bool
	drained   bool
	drainedCh chan struct{}
}

func newKeySlotPool(
	key SelectionKey,
	generation string,
	rootDir string,
	dataset SnapshotDataset,
	desktopSel DesktopSelection,
	coreSupport map[string]string,
	immutable bool,
	slotsPerKey int,
) *keySlotPool {
	return &keySlotPool{
		key:         key,
		generation:  generation,
		rootDir:     rootDir,
		dataset:     cloneSnapshotDataset(dataset),
		desktopSel:  desktopSel,
		coreSupport: cloneStringMap(coreSupport),
		immutable:   immutable,
		sem:         make(chan struct{}, slotsPerKey),
		drainedCh:   make(chan struct{}),
	}
}

func (kp *keySlotPool) reserveWaiter() {
	kp.mu.Lock()
	kp.inFlight++
	kp.waiters++
	kp.mu.Unlock()
}

func (kp *keySlotPool) popIdleAndCompleteWait() *SqliteContext {
	kp.mu.Lock()
	kp.waiters--
	var sc *SqliteContext
	if n := len(kp.idle); n > 0 {
		sc = kp.idle[n-1]
		kp.idle[n-1] = nil
		kp.idle = kp.idle[:n-1]
	}
	kp.mu.Unlock()
	return sc
}

func (kp *keySlotPool) cancelWaiter() {
	var toClose []*SqliteContext
	kp.mu.Lock()
	kp.waiters--
	kp.inFlight--
	if kp.draining {
		if kp.inFlight == 0 {
			toClose = append(toClose, kp.idle...)
			kp.idle = nil
			if !kp.drained {
				kp.drained = true
				close(kp.drainedCh)
			}
		} else if len(kp.idle) > kp.waiters {
			excess := len(kp.idle) - kp.waiters
			toClose = append(toClose, kp.idle[:excess]...)
			kp.idle = kp.idle[excess:]
		}
	}
	kp.mu.Unlock()
	for _, sc := range toClose {
		_ = sc.Close()
	}
}

func (kp *keySlotPool) releaseWithoutSlot() {
	var toClose []*SqliteContext
	kp.mu.Lock()
	kp.inFlight--
	if kp.draining && kp.inFlight == 0 {
		toClose = append(toClose, kp.idle...)
		kp.idle = nil
		if !kp.drained {
			kp.drained = true
			close(kp.drainedCh)
		}
	}
	kp.mu.Unlock()
	<-kp.sem
	for _, sc := range toClose {
		_ = sc.Close()
	}
}

func (kp *keySlotPool) releaseSlot(sc *SqliteContext) {
	var toClose []*SqliteContext
	kp.mu.Lock()
	kp.inFlight--
	if kp.draining {
		if kp.waiters > 0 {
			kp.idle = append(kp.idle, sc)
		} else {
			toClose = append(toClose, sc)
		}
		if kp.inFlight == 0 {
			toClose = append(toClose, kp.idle...)
			kp.idle = nil
			if !kp.drained {
				kp.drained = true
				close(kp.drainedCh)
			}
		}
	} else {
		kp.idle = append(kp.idle, sc)
	}
	kp.mu.Unlock()
	<-kp.sem
	for _, item := range toClose {
		_ = item.Close()
	}
}

// beginDrain marks kp as draining and returns any excess idle SqliteContexts to close outside locks,
// along with whether kp is already fully drained.
func (kp *keySlotPool) beginDrain() ([]*SqliteContext, bool) {
	var toClose []*SqliteContext
	kp.mu.Lock()
	kp.draining = true
	if kp.inFlight == 0 {
		toClose = append(toClose, kp.idle...)
		kp.idle = nil
		if !kp.drained {
			kp.drained = true
			close(kp.drainedCh)
		}
	} else if len(kp.idle) > kp.waiters {
		excess := len(kp.idle) - kp.waiters
		toClose = append(toClose, kp.idle[:excess]...)
		kp.idle = kp.idle[excess:]
	}
	done := kp.drained
	kp.mu.Unlock()
	return toClose, done
}

func (kp *keySlotPool) isDrained() bool {
	kp.mu.Lock()
	done := kp.drained
	kp.mu.Unlock()
	return done
}

func (kp *keySlotPool) counts() (idle, inFlight int) {
	kp.mu.Lock()
	idle = len(kp.idle)
	inFlight = kp.inFlight
	kp.mu.Unlock()
	return idle, inFlight
}

// Acquire borrows an independent read-only *ContextService slot for selection bound to sessionPrefs.
// Multiple concurrent Acquire calls for the same SelectionKey execute in parallel across up to SlotsPerKey
// independent SqliteContext instances without serializing on a shared desktop mutex.
// If sessionPrefs is nil, an isolated default in-memory DesktopConfig is allocated for the lease.
func (p *ReadOnlyContextPool) Acquire(ctx context.Context, selection SelectionKey, sessionPrefs *DesktopConfig) (*ReadOnlyLease, error) {
	return p.acquire(ctx, "", selection, sessionPrefs)
}

// AcquireByContextID decodes a stateless web context ID, verifies its generation matches the active
// catalog atomically (returning ErrStaleWebContext if superseded by Reload), and borrows a slot.
func (p *ReadOnlyContextPool) AcquireByContextID(ctx context.Context, contextID string, sessionPrefs *DesktopConfig) (*ReadOnlyLease, error) {
	gen, datasetID, su, hierarchy, err := DecodeWebContextID(contextID)
	if err != nil {
		return nil, err
	}
	return p.acquire(ctx, gen, SelectionKey{DatasetID: datasetID, SU: su, Hierarchy: hierarchy}, sessionPrefs)
}

func (p *ReadOnlyContextPool) acquire(ctx context.Context, expectedGeneration string, selection SelectionKey, sessionPrefs *DesktopConfig) (*ReadOnlyLease, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	prefs := sessionPrefs
	if prefs == nil {
		var err error
		prefs, err = NewInMemoryDesktopConfig(nil)
		if err != nil {
			return nil, fmt.Errorf("initialize ephemeral session preferences: %w", err)
		}
	} else if !prefs.IsMemoryOnly() {
		return nil, errors.New("read-only context pool requires an in-memory DesktopConfig")
	}

	key := normalizeSelectionKey(selection)
	if key.DatasetID == "" {
		return nil, fmt.Errorf("%w: empty datasetId", ErrUnknownDataset)
	}
	if key.SU != "None" && !ProjectNamePattern.MatchString(key.SU) {
		return nil, fmt.Errorf("invalid SU name %q", key.SU)
	}
	if key.Hierarchy != "None" && !ProjectNamePattern.MatchString(key.Hierarchy) {
		return nil, fmt.Errorf("invalid hierarchy name %q", key.Hierarchy)
	}

	var (
		kp           *keySlotPool
		evictedClose []*SqliteContext
	)

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil, ErrPoolClosed
	}
	p.pruneDrainedLocked()
	gen := p.active
	if gen == nil {
		p.mu.Unlock()
		return nil, ErrPoolClosed
	}
	if expectedGeneration != "" && gen.generation != expectedGeneration {
		p.mu.Unlock()
		return nil, fmt.Errorf("%w: token generation %q != active %q", ErrStaleWebContext, expectedGeneration, gen.generation)
	}
	ds, ok := gen.datasetsByID[key.DatasetID]
	if !ok {
		p.mu.Unlock()
		return nil, fmt.Errorf("%w: %q", ErrUnknownDataset, key.DatasetID)
	}

	if elem, exists := gen.entries[key]; exists {
		gen.lru.MoveToFront(elem)
		kp = elem.Value.(*keySlotPool)
	} else {
		desktopSel := resolveDatasetDesktopSelection(ds, key)
		kp = newKeySlotPool(
			key,
			gen.generation,
			gen.catalog.RootDir,
			ds,
			desktopSel,
			gen.coreSupport,
			gen.catalog.Immutable,
			p.slotsPerKey,
		)
		elem := gen.lru.PushFront(kp)
		gen.entries[key] = elem

		if gen.lru.Len() > p.maxPools {
			oldest := gen.lru.Back()
			if oldest != nil {
				gen.lru.Remove(oldest)
				evicted := oldest.Value.(*keySlotPool)
				delete(gen.entries, evicted.key)
				var done bool
				evictedClose, done = evicted.beginDrain()
				if !done {
					p.draining = append(p.draining, evicted)
				}
			}
		}
	}
	kp.reserveWaiter()
	p.mu.Unlock()

	for _, sc := range evictedClose {
		_ = sc.Close()
	}

	// Wait for a slot permit on this SelectionKey without holding p.mu.
	select {
	case kp.sem <- struct{}{}:
	case <-ctx.Done():
		kp.cancelWaiter()
		return nil, ctx.Err()
	}

	if err := ctx.Err(); err != nil {
		<-kp.sem
		kp.cancelWaiter()
		return nil, err
	}

	sc := kp.popIdleAndCompleteWait()
	if sc == nil {
		var err error
		sc, err = NewReadOnlySQLiteContext(ctx, kp.desktopSel, kp.coreSupport, nil, kp.immutable)
		if err != nil {
			kp.releaseWithoutSlot()
			return nil, err
		}
	}

	contextID := EncodeWebContextID(kp.generation, kp.key.DatasetID, kp.key.SU, kp.key.Hierarchy)
	hierarchyFile := ""
	if kp.desktopSel.Hierarchy != "None" && kp.desktopSel.HierarchyPath != "" {
		hierarchyFile = filepath.Base(kp.desktopSel.HierarchyPath)
	}
	projects := &ProjectService{
		Root:            kp.rootDir,
		Config:          "",
		Active:          kp.desktopSel.Project,
		ActiveSU:        kp.desktopSel.SU,
		activeHierarchy: kp.desktopSel.Hierarchy,
		hierarchyFile:   hierarchyFile,
		Preferences:     prefs,
		Sqlite:          sc,
		SupportPaths:    cloneStringMap(kp.coreSupport),
		ContextID:       contextID,
	}
	plots := &PlotService{
		Projects:      projects,
		AuditStrength: 0,
		CurrentUser:   "WebReader",
		SiteCodes:     p.siteCodes,
		ParentCodes:   p.parentCodes,
	}
	ctxService, err := NewContextService(projects, plots)
	if err != nil {
		kp.releaseSlot(sc)
		return nil, err
	}

	return &ReadOnlyLease{
		Context:    ctxService,
		ContextID:  contextID,
		Generation: kp.generation,
		Selection:  kp.key,
		Dataset:    cloneSnapshotDataset(kp.dataset),
		releaseFn: func() {
			kp.releaseSlot(sc)
		},
	}, nil
}
