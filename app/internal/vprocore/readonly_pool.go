package vprocore

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/references"
	"github.com/boostao/vpro/app/internal/sqlutil"
)

const (
	DefaultReadOnlySlotsPerKey = 6
	DefaultReadOnlyMaxPools    = 16

	webContextIDPrefix   = "vproweb1:"
	maxWebContextIDBytes = 2048
)

var (
	// ErrPoolClosed is returned when Acquire or Reload is called on a closed ReadOnlyContextPool.
	ErrPoolClosed = errors.New("read-only context pool is closed")
	// ErrStaleWebContext is returned when a decoded web context ID belongs to a superseded catalog generation.
	ErrStaleWebContext = errors.New("web context generation is stale; reload snapshot selection")
	// ErrUnknownDataset is returned when a selection references a dataset ID not present in the active catalog.
	ErrUnknownDataset = errors.New("snapshot dataset not found")
)

// SnapshotDataset describes one immutable VP08 project database published in a SnapshotCatalog.
type SnapshotDataset struct {
	ID               string            `json:"id"`
	Label            string            `json:"label"`
	Project          string            `json:"project"`
	ProjectPath      string            `json:"projectPath"`
	SUPaths          map[string]string `json:"suPaths,omitempty"`
	HierarchyPaths   map[string]string `json:"hierarchyPaths,omitempty"`
	DefaultSU        string            `json:"defaultSu,omitempty"`
	DefaultHierarchy string            `json:"defaultHierarchy,omitempty"`
	PlotCount        int               `json:"plotCount,omitempty"`
	SUs              []SUInfo          `json:"sus,omitempty"`
	Hierarchies      []HierarchyInfo   `json:"hierarchies,omitempty"`
}

// SnapshotCatalog describes an atomic read-only snapshot generation served by ReadOnlyContextPool.
type SnapshotCatalog struct {
	Generation   string            `json:"generation"`
	SnapshotID   string            `json:"snapshotId,omitempty"`
	PublishedAt  string            `json:"publishedAt,omitempty"`
	Redacted     bool              `json:"redacted"`
	RootDir      string            `json:"rootDir,omitempty"`
	SupportPaths map[string]string `json:"supportPaths"`
	Datasets     []SnapshotDataset `json:"datasets"`
	Immutable    bool              `json:"immutable"`
}

// SelectionKey uniquely identifies a pooled read-only view (dataset + active SU + active Hierarchy).
type SelectionKey struct {
	DatasetID string `json:"datasetId"`
	SU        string `json:"su"`
	Hierarchy string `json:"hierarchy"`
}

func normalizeSelectionKey(k SelectionKey) SelectionKey {
	k.DatasetID = strings.TrimSpace(k.DatasetID)
	k.SU = strings.TrimSpace(k.SU)
	if k.SU == "" {
		k.SU = "None"
	}
	k.Hierarchy = strings.TrimSpace(k.Hierarchy)
	if k.Hierarchy == "" {
		k.Hierarchy = "None"
	}
	return k
}

type webContextTokenPayload struct {
	G string `json:"g"`
	D string `json:"d"`
	S string `json:"s"`
	H string `json:"h"`
}

// EncodeWebContextID encodes a stateless, URL/JSON-safe web context identity token
// binding a catalog generation and (datasetID, su, hierarchy) selection.
func EncodeWebContextID(generation, datasetID, su, hierarchy string) string {
	su = strings.TrimSpace(su)
	if su == "" {
		su = "None"
	}
	hierarchy = strings.TrimSpace(hierarchy)
	if hierarchy == "" {
		hierarchy = "None"
	}
	raw, err := json.Marshal(webContextTokenPayload{
		G: strings.TrimSpace(generation),
		D: strings.TrimSpace(datasetID),
		S: su,
		H: hierarchy,
	})
	if err != nil {
		return ""
	}
	return webContextIDPrefix + base64.RawURLEncoding.EncodeToString(raw)
}

// DecodeWebContextID decodes and validates a stateless web context identity token produced by EncodeWebContextID.
func DecodeWebContextID(id string) (generation, datasetID, su, hierarchy string, err error) {
	if len(id) == 0 || len(id) > maxWebContextIDBytes || !strings.HasPrefix(id, webContextIDPrefix) {
		return "", "", "", "", errors.New("invalid web context identity token")
	}
	encoded := id[len(webContextIDPrefix):]
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", "", "", "", fmt.Errorf("decode web context identity token: %w", err)
	}
	var payload webContextTokenPayload
	if err := sqlutil.DecodeStrictJSON(raw, &payload); err != nil {
		return "", "", "", "", fmt.Errorf("parse web context identity payload: %w", err)
	}
	for _, field := range []string{payload.G, payload.D, payload.S, payload.H} {
		if !utf8.ValidString(field) || strings.ContainsRune(field, 0) {
			return "", "", "", "", errors.New("web context identity contains invalid text")
		}
	}
	if strings.TrimSpace(payload.G) == "" || strings.TrimSpace(payload.D) == "" {
		return "", "", "", "", errors.New("web context identity requires non-empty generation and datasetId")
	}
	if payload.S == "" {
		payload.S = "None"
	}
	if payload.H == "" {
		payload.H = "None"
	}
	if payload.S != "None" && !ProjectNamePattern.MatchString(payload.S) {
		return "", "", "", "", fmt.Errorf("invalid SU name %q in web context identity", payload.S)
	}
	if payload.H != "None" && !ProjectNamePattern.MatchString(payload.H) {
		return "", "", "", "", fmt.Errorf("invalid hierarchy name %q in web context identity", payload.H)
	}
	return payload.G, payload.D, payload.S, payload.H, nil
}

// ReadOnlyPoolOptions configures bounded slot concurrency and LRU capacity for ReadOnlyContextPool.
type ReadOnlyPoolOptions struct {
	SlotsPerKey int
	MaxPools    int
	SiteCodes   *references.SiteCodeService
	ParentCodes *references.ParentCodeService
}

// ReadOnlyPoolStats summarizes active and draining pool utilization for diagnostics/health checks.
type ReadOnlyPoolStats struct {
	Generation     string `json:"generation"`
	ActivePools    int    `json:"activePools"`
	IdleSlots      int    `json:"idleSlots"`
	InFlightLeases int    `json:"inFlightLeases"`
	DrainingPools  int    `json:"drainingPools"`
	Closed         bool   `json:"closed"`
}

// ReadOnlyLease holds an exclusive borrowed read-only ContextService bound to a session's in-memory DesktopConfig.
// Callers must invoke Release() when finished; Release() is idempotent.
type ReadOnlyLease struct {
	Context    *ContextService
	ContextID  string
	Generation string
	Selection  SelectionKey
	Dataset    SnapshotDataset

	releaseFn func()
	once      sync.Once
}

// Release returns the borrowed SqliteContext slot to its pool (or closes it if the pool is draining/closed).
func (l *ReadOnlyLease) Release() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		if l.releaseFn != nil {
			l.releaseFn()
		}
	})
}

// ReadOnlyContextPool manages a bounded LRU of concurrent read-only SqliteContext slot pools
// keyed by SelectionKey{DatasetID, SU, Hierarchy}, supporting stateless web context tokens,
// per-session in-memory DesktopConfig isolation, and atomic zero-drop snapshot reloads.
type ReadOnlyContextPool struct {
	slotsPerKey int
	maxPools    int
	siteCodes   *references.SiteCodeService
	parentCodes *references.ParentCodeService

	mu       sync.Mutex
	active   *catalogGeneration
	draining []*keySlotPool
	closed   bool
}

// NewReadOnlyContextPool creates a concurrent read-only context pool backed by catalog.
func NewReadOnlyContextPool(catalog SnapshotCatalog, opts ...ReadOnlyPoolOptions) (*ReadOnlyContextPool, error) {
	gen, err := buildCatalogGeneration(catalog)
	if err != nil {
		return nil, err
	}
	var cfg ReadOnlyPoolOptions
	if len(opts) > 0 {
		cfg = opts[0]
	}
	slotsPerKey := cfg.SlotsPerKey
	if slotsPerKey <= 0 {
		slotsPerKey = DefaultReadOnlySlotsPerKey
	}
	maxPools := cfg.MaxPools
	if maxPools <= 0 {
		maxPools = DefaultReadOnlyMaxPools
	}
	return &ReadOnlyContextPool{
		slotsPerKey: slotsPerKey,
		maxPools:    maxPools,
		siteCodes:   cfg.SiteCodes,
		parentCodes: cfg.ParentCodes,
		active:      gen,
	}, nil
}

// Generation returns the active catalog generation identifier.
func (p *ReadOnlyContextPool) Generation() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active == nil {
		return ""
	}
	return p.active.generation
}

// Catalog returns a defensive copy of the currently active SnapshotCatalog.
func (p *ReadOnlyContextPool) Catalog() SnapshotCatalog {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active == nil {
		return SnapshotCatalog{}
	}
	return cloneSnapshotCatalog(p.active.catalog)
}

// Stats returns a point-in-time snapshot of pool capacity, active leases, and draining pools.
func (p *ReadOnlyContextPool) Stats() ReadOnlyPoolStats {
	p.mu.Lock()
	p.pruneDrainedLocked()
	stats := ReadOnlyPoolStats{
		Closed: p.closed,
	}
	var activePools []*keySlotPool
	if p.active != nil {
		stats.Generation = p.active.generation
		stats.ActivePools = len(p.active.entries)
		activePools = make([]*keySlotPool, 0, len(p.active.entries))
		for _, elem := range p.active.entries {
			activePools = append(activePools, elem.Value.(*keySlotPool))
		}
	}
	draining := append([]*keySlotPool(nil), p.draining...)
	p.mu.Unlock()

	for _, kp := range activePools {
		idle, inFlight := kp.counts()
		stats.IdleSlots += idle
		stats.InFlightLeases += inFlight
	}
	for _, kp := range draining {
		if !kp.isDrained() {
			stats.DrainingPools++
			idle, inFlight := kp.counts()
			stats.IdleSlots += idle
			stats.InFlightLeases += inFlight
		}
	}
	return stats
}

// Reload atomically replaces the active SnapshotCatalog with newCatalog.
// All new Acquire calls immediately route to newCatalog while any in-flight leases on the
// previous generation finish cleanly without interruption; old SQLite handles close as soon
// as idle or released.
func (p *ReadOnlyContextPool) Reload(newCatalog SnapshotCatalog) error {
	nextGen, err := buildCatalogGeneration(newCatalog)
	if err != nil {
		return err
	}

	var toClose []*SqliteContext
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return ErrPoolClosed
	}
	oldGen := p.active
	p.active = nextGen
	if oldGen != nil {
		for _, elem := range oldGen.entries {
			kp := elem.Value.(*keySlotPool)
			idleToClose, done := kp.beginDrain()
			toClose = append(toClose, idleToClose...)
			if !done {
				p.draining = append(p.draining, kp)
			}
		}
	}
	p.pruneDrainedLocked()
	p.mu.Unlock()

	for _, sc := range toClose {
		_ = sc.Close()
	}
	return nil
}

// WaitDrained blocks until all previously evicted or reloaded slot pools have finished
// their in-flight reads and closed their SQLite handles, or until ctx is cancelled.
func (p *ReadOnlyContextPool) WaitDrained(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		p.mu.Lock()
		p.pruneDrainedLocked()
		if len(p.draining) == 0 {
			p.mu.Unlock()
			return nil
		}
		ch := p.draining[0].drainedCh
		p.mu.Unlock()

		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Close marks the pool closed, closes all idle SQLite handles immediately, and marks any
// active in-flight slots to close automatically on Release().
func (p *ReadOnlyContextPool) Close() error {
	var toClose []*SqliteContext
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	oldGen := p.active
	p.active = nil
	if oldGen != nil {
		for _, elem := range oldGen.entries {
			kp := elem.Value.(*keySlotPool)
			idleToClose, done := kp.beginDrain()
			toClose = append(toClose, idleToClose...)
			if !done {
				p.draining = append(p.draining, kp)
			}
		}
	}
	p.pruneDrainedLocked()
	p.mu.Unlock()

	var closeErr error
	for _, sc := range toClose {
		closeErr = errors.Join(closeErr, sc.Close())
	}
	return closeErr
}

func (p *ReadOnlyContextPool) pruneDrainedLocked() {
	if len(p.draining) == 0 {
		return
	}
	kept := p.draining[:0]
	for _, kp := range p.draining {
		if !kp.isDrained() {
			kept = append(kept, kp)
		}
	}
	for i := len(kept); i < len(p.draining); i++ {
		p.draining[i] = nil
	}
	p.draining = kept
}
