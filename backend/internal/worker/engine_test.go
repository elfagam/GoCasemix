package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/crypto"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
	"github.com/rsas/gocasemix/backend/internal/worker/vklaim"
)

type claimRow struct {
	NoSEP             string
	StatusKlaim       string
	TarifINACBG       int64
	NilaiDisetujui    int64
	TglKirimKlaim     *time.Time
	IDRGCode          *string
	SIMRSUpdatedAt    time.Time
	EKlaimSyncedAt    *time.Time
}

type fakeStore struct {
	mu           sync.Mutex
	claims       map[string]*claimRow
	checkpoints  map[string]Checkpoint
	logs         []SyncLog
	mvRefreshes  int
}

func TestTriggerDisabledEKlaim(t *testing.T) {
	engine := NewEngine(nil, nil, nil, nil, EngineOptions{})
	res, err := engine.TriggerWorker(context.Background(), WorkerBEKlaim)
	if !errors.Is(err, ErrWorkerDisabled) || res.Status != "DISABLED" {
		t.Fatalf("disabled E-Klaim trigger returned status %s, error %v", res.Status, err)
	}
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		claims:      make(map[string]*claimRow),
		checkpoints: make(map[string]Checkpoint),
	}
}

func (s *fakeStore) UpsertClaimFromSIMRS(_ context.Context, ep simrs.SIMRSEpisode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.claims[ep.NoSEP]
	if !ok {
		c = &claimRow{NoSEP: ep.NoSEP, StatusKlaim: "BELUM_KIRIM"}
		s.claims[ep.NoSEP] = c
	}
	c.SIMRSUpdatedAt = ep.SIMRSUpdatedAt
	return nil
}

func (s *fakeStore) ListPendingEKlaimSEPs(_ context.Context, _ int) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for sep, c := range s.claims {
		if c.EKlaimSyncedAt == nil || c.SIMRSUpdatedAt.After(*c.EKlaimSyncedAt) {
			out = append(out, sep)
		}
	}
	return out, nil
}

func (s *fakeStore) UpdateClaimFromEKlaim(_ context.Context, res eklaim.EKlaimGroupingResult, enableIDRG bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.claims[res.NoSEP]
	if !ok {
		return nil
	}
	if res.TarifINACBG > 0 {
		c.TarifINACBG = res.TarifINACBG
	}
	if res.TglKirimKlaim != nil {
		c.TglKirimKlaim = res.TglKirimKlaim
	}
	if enableIDRG && res.IDRGCode != nil {
		c.IDRGCode = res.IDRGCode
	}
	// Safe promotion invariant: ONLY promote BELUM_KIRIM -> TERKIRIM when tgl_kirim_klaim IS NOT NULL
	if res.TglKirimKlaim != nil && c.StatusKlaim == "BELUM_KIRIM" {
		c.StatusKlaim = "TERKIRIM"
	}
	now := time.Now().UTC()
	c.EKlaimSyncedAt = &now
	return nil
}

func (s *fakeStore) UpdateClaimFromVKlaim(_ context.Context, rec vklaim.VKlaimRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.claims[rec.NoSEP]
	if !ok {
		return nil
	}
	c.StatusKlaim = rec.StatusKlaim
	c.NilaiDisetujui = rec.NilaiDisetujui
	return nil
}

func (s *fakeStore) GetCheckpoint(_ context.Context, workerName string) (Checkpoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cp, ok := s.checkpoints[workerName]; ok {
		return cp, nil
	}
	return Checkpoint{WorkerName: workerName, LastStatus: "IDLE"}, nil
}

func (s *fakeStore) SaveCheckpoint(_ context.Context, cp Checkpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checkpoints[cp.WorkerName] = cp
	return nil
}

func (s *fakeStore) CreateSyncLog(_ context.Context, l SyncLog) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l.ID = int64(len(s.logs) + 1)
	s.logs = append(s.logs, l)
	return l.ID, nil
}

func (s *fakeStore) FinishSyncLog(_ context.Context, l SyncLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.logs {
		if s.logs[i].ID == l.ID {
			s.logs[i] = l
			return nil
		}
	}
	return nil
}

func (s *fakeStore) ListSyncCheckpoints(_ context.Context) ([]Checkpoint, error) { return nil, nil }
func (s *fakeStore) ListRecentSyncLogs(_ context.Context, _ int) ([]SyncLog, error) {
	return s.logs, nil
}

func (s *fakeStore) RefreshMaterializedViews(_ context.Context, _ []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mvRefreshes++
	return nil
}

func TestEngine_EndToEndThreeWorkersAndSafePromotion(t *testing.T) {
	store := newFakeStore()
	eng := NewEngine(
		store,
		simrs.NewMockAdapter(),
		eklaim.NewMockAdapter(false), // ENABLE_IDRG=false
		vklaim.NewMockAdapter(),
		EngineOptions{
			EnableIDRG:       false,
			MaxRetries:       3,
			BaseBackoff:      time.Millisecond,
			MVDebounceWindow: 10 * time.Minute, // Verify debounce suppresses 2nd/3rd MV refresh
		},
	)

	ctx := context.Background()

	// 1. Worker A upserts 2 SEPs as BELUM_KIRIM and triggers MV refresh #1
	resA, err := eng.RunWorkerA(ctx)
	if err != nil {
		t.Fatalf("RunWorkerA failed: %v", err)
	}
	if resA.RecordsUpserted != 2 || !resA.MVRefreshed {
		t.Fatalf("unexpected Worker A result: %+v", resA)
	}

	// 2. Worker B promotes BELUM_KIRIM -> TERKIRIM and keeps IDRGCode nil when ENABLE_IDRG=false
	resB, err := eng.RunWorkerB(ctx)
	if err != nil {
		t.Fatalf("RunWorkerB failed: %v", err)
	}
	if resB.RecordsUpserted != 2 || resB.MVRefreshed {
		t.Fatalf("expected 2 upserted and debounced MVRefresh=false, got %+v", resB)
	}
	c1 := store.claims["1801R0010127V000101"]
	if c1.StatusKlaim != "TERKIRIM" || c1.IDRGCode != nil {
		t.Fatalf("expected TERKIRIM and nil IDRGCode, got status=%s idrg=%v", c1.StatusKlaim, c1.IDRGCode)
	}

	// 3. Worker C promotes 1801R0010127V000101 -> LAYAK with NilaiDisetujui=7850000
	resC, err := eng.RunWorkerC(ctx)
	if err != nil {
		t.Fatalf("RunWorkerC failed: %v", err)
	}
	if resC.RecordsUpserted != 1 {
		t.Fatalf("expected 1 upserted in Worker C, got %+v", resC)
	}
	if c1.StatusKlaim != "LAYAK" || c1.NilaiDisetujui != 7850000 {
		t.Fatalf("expected LAYAK & 7850000, got status=%s approved=%d", c1.StatusKlaim, c1.NilaiDisetujui)
	}

	// 4. Re-running Worker B after SIMRS update MUST NOT overwrite LAYAK back to TERKIRIM!
	c1.SIMRSUpdatedAt = time.Now().UTC().Add(time.Hour)
	if _, err := eng.RunWorkerB(ctx); err != nil {
		t.Fatalf("second RunWorkerB failed: %v", err)
	}
	if c1.StatusKlaim != "LAYAK" {
		t.Fatalf("Worker B violated column ownership: overwrote LAYAK to %s", c1.StatusKlaim)
	}
	if store.mvRefreshes != 1 {
		t.Fatalf("expected debounced MV refresh count 1, got %d", store.mvRefreshes)
	}
}

type flakyEKlaim struct {
	attempts int
	err      error
}

func (f *flakyEKlaim) GetClaimData(_ context.Context, _ string) (*eklaim.EKlaimGroupingResult, error) {
	f.attempts++
	return nil, f.err
}
func (f *flakyEKlaim) HealthCheck(_ context.Context) error { return nil }

func TestEngine_CryptoAuthFailFastNoRetry(t *testing.T) {
	store := newFakeStore()
	_ = store.UpsertClaimFromSIMRS(context.Background(), simrs.SIMRSEpisode{
		NoSEP:          "SEP-FAILFAST",
		SIMRSUpdatedAt: time.Now().UTC(),
	})

	flaky := &flakyEKlaim{err: crypto.ErrCryptoAuth}
	eng := NewEngine(store, simrs.NewMockAdapter(), flaky, vklaim.NewMockAdapter(), EngineOptions{
		MaxRetries:  5,
		BaseBackoff: time.Millisecond,
	})

	_, err := eng.RunWorkerB(context.Background())
	if !errors.Is(err, crypto.ErrCryptoAuth) {
		t.Fatalf("expected ErrCryptoAuth, got %v", err)
	}
	if flaky.attempts != 1 {
		t.Fatalf("expected fail-fast (1 attempt), got %d attempts", flaky.attempts)
	}
}

func TestEngine_WorkerB_ErrClaimNotFoundNoRetryAndNonDestructive(t *testing.T) {
	store := newFakeStore()
	_ = store.UpsertClaimFromSIMRS(context.Background(), simrs.SIMRSEpisode{
		NoSEP:          "SEP-E2004-MISSING",
		SIMRSUpdatedAt: time.Now().UTC().Add(-time.Minute),
	})
	// Simulate V-Klaim backfilled tariff already present on the claim.
	store.claims["SEP-E2004-MISSING"].TarifINACBG = 6500000
	store.claims["SEP-E2004-MISSING"].StatusKlaim = "LAYAK"

	flaky := &flakyEKlaim{err: eklaim.ErrClaimNotFound}
	eng := NewEngine(store, simrs.NewMockAdapter(), flaky, vklaim.NewMockAdapter(), EngineOptions{
		MaxRetries:  5,
		BaseBackoff: time.Millisecond,
	})
	if eng.opts.EKlaimBatchSize != 500 {
		t.Fatalf("expected default EKlaimBatchSize=500, got %d", eng.opts.EKlaimBatchSize)
	}

	res, err := eng.RunWorkerB(context.Background())
	if err != nil {
		t.Fatalf("RunWorkerB should not fail on E2004, got: %v", err)
	}
	if flaky.attempts != 1 {
		t.Fatalf("expected zero retries on ErrClaimNotFound (1 attempt), got %d", flaky.attempts)
	}
	if res.Status != "SUCCESS" || res.RecordsFailed != 0 || res.RecordsFetched != 1 {
		t.Fatalf("expected SUCCESS with 0 failures and 1 fetched, got %+v", res)
	}

	c := store.claims["SEP-E2004-MISSING"]
	if c.EKlaimSyncedAt == nil {
		t.Fatalf("expected eklaim_synced_at to be stamped on E2004")
	}
	if c.TarifINACBG != 6500000 || c.StatusKlaim != "LAYAK" {
		t.Fatalf("E2004 stamp must be non-destructive: got tarif=%d status=%s", c.TarifINACBG, c.StatusKlaim)
	}

	// Verify claim is no longer pending (no head-of-line blocking).
	pending, _ := store.ListPendingEKlaimSEPs(context.Background(), 500)
	if len(pending) != 0 {
		t.Fatalf("expected 0 pending SEPs after E2004 stamp, got %v", pending)
	}
}

func TestVKlaim_StripPIIInMemory(t *testing.T) {
	rawJSON := `{"klaim":[{"noSEP":"1801R0010127V000555","status":"LAYAK","tglVerifikasi":"2027-01-15","biaya":{"bySetujui":"9200000"},"peserta":{"nama":"RAHASIA PASIEN","noKartu":"0001234567890","noMR":"RM-123456","nik":"7571010101900001"}}]}`
	recs, err := vklaim.ParseMonitoringJSON(rawJSON)
	if err != nil {
		t.Fatalf("ParseMonitoringJSON failed: %v", err)
	}
	if len(recs) != 1 || recs[0].NoSEP != "1801R0010127V000555" || recs[0].NilaiDisetujui != 9200000 || recs[0].StatusKlaim != "LAYAK" {
		t.Fatalf("unexpected parsed record: %+v", recs)
	}
}

type stubSIMRSProvider struct {
	episodes         []simrs.SIMRSEpisode
	lastUpdatedSince *time.Time
}

func (s *stubSIMRSProvider) FetchEpisodes(_ context.Context, req simrs.FetchEpisodesRequest) (simrs.FetchEpisodesResponse, error) {
	s.lastUpdatedSince = req.UpdatedSince
	return simrs.FetchEpisodesResponse{
		Data: s.episodes,
	}, nil
}

func (s *stubSIMRSProvider) FetchEpisodeBySEP(_ context.Context, _ string) (*simrs.SIMRSEpisode, error) {
	return nil, nil
}

func (s *stubSIMRSProvider) HealthCheck(_ context.Context) error { return nil }

func TestEngine_WorkerAClampsFutureWatermark(t *testing.T) {
	fixedNow := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	futureTS := fixedNow.Add(20 * 24 * time.Hour)

	t.Run("caps future SIMRSUpdatedAt at current clock", func(t *testing.T) {
		store := newFakeStore()
		prov := &stubSIMRSProvider{
			episodes: []simrs.SIMRSEpisode{
				{
					NoSEP:          "1801R0011226V000999",
					SIMRSUpdatedAt: futureTS,
				},
			},
		}
		eng := NewEngine(store, prov, nil, nil, EngineOptions{
			MaxRetries:  1,
			BaseBackoff: time.Millisecond,
		})
		eng.nowFn = func() time.Time { return fixedNow }

		res, err := eng.RunWorkerA(context.Background())
		if err != nil {
			t.Fatalf("RunWorkerA failed: %v", err)
		}
		if res.RecordsUpserted != 1 {
			t.Fatalf("expected 1 upserted, got %d", res.RecordsUpserted)
		}

		cp, err := store.GetCheckpoint(context.Background(), WorkerASIMRS)
		if err != nil {
			t.Fatalf("GetCheckpoint failed: %v", err)
		}
		if cp.LastWatermarkTS == nil {
			t.Fatalf("expected LastWatermarkTS to be set, got nil")
		}
		if cp.LastWatermarkTS.After(fixedNow) {
			t.Fatalf("expected LastWatermarkTS <= %v, got %v", fixedNow, *cp.LastWatermarkTS)
		}
		if !cp.LastWatermarkTS.Equal(fixedNow) {
			t.Fatalf("expected LastWatermarkTS == %v, got %v", fixedNow, *cp.LastWatermarkTS)
		}
	})

	t.Run("self-heals previously pinned future watermark", func(t *testing.T) {
		store := newFakeStore()
		pinnedFuture := fixedNow.Add(19 * 24 * time.Hour)
		_ = store.SaveCheckpoint(context.Background(), Checkpoint{
			WorkerName:      WorkerASIMRS,
			LastWatermarkTS: &pinnedFuture,
			LastStatus:      "SUCCESS",
		})

		prov := &stubSIMRSProvider{
			episodes: []simrs.SIMRSEpisode{
				{
					NoSEP:          "1801R0011226V000998",
					SIMRSUpdatedAt: futureTS,
				},
			},
		}
		eng := NewEngine(store, prov, nil, nil, EngineOptions{
			MaxRetries:  1,
			BaseBackoff: time.Millisecond,
		})
		eng.nowFn = func() time.Time { return fixedNow }

		if _, err := eng.RunWorkerA(context.Background()); err != nil {
			t.Fatalf("RunWorkerA failed: %v", err)
		}
		if prov.lastUpdatedSince == nil || prov.lastUpdatedSince.After(fixedNow) {
			t.Fatalf("expected clamped UpdatedSince <= %v, got %v", fixedNow, prov.lastUpdatedSince)
		}

		cp, _ := store.GetCheckpoint(context.Background(), WorkerASIMRS)
		if cp.LastWatermarkTS == nil || cp.LastWatermarkTS.After(fixedNow) {
			t.Fatalf("expected self-healed LastWatermarkTS <= %v, got %v", fixedNow, cp.LastWatermarkTS)
		}
	})

	t.Run("preserves normal past watermark without regressing", func(t *testing.T) {
		store := newFakeStore()
		prevWM := fixedNow.Add(-2 * time.Hour)
		_ = store.SaveCheckpoint(context.Background(), Checkpoint{
			WorkerName:      WorkerASIMRS,
			LastWatermarkTS: &prevWM,
			LastStatus:      "SUCCESS",
		})

		newerPast := fixedNow.Add(-30 * time.Minute)
		prov := &stubSIMRSProvider{
			episodes: []simrs.SIMRSEpisode{
				{
					NoSEP:          "1801R0011226V000997",
					SIMRSUpdatedAt: newerPast,
				},
			},
		}
		eng := NewEngine(store, prov, nil, nil, EngineOptions{
			MaxRetries:  1,
			BaseBackoff: time.Millisecond,
		})
		eng.nowFn = func() time.Time { return fixedNow }

		if _, err := eng.RunWorkerA(context.Background()); err != nil {
			t.Fatalf("RunWorkerA failed: %v", err)
		}
		cp, _ := store.GetCheckpoint(context.Background(), WorkerASIMRS)
		if cp.LastWatermarkTS == nil || !cp.LastWatermarkTS.Equal(newerPast) {
			t.Fatalf("expected LastWatermarkTS == %v, got %v", newerPast, cp.LastWatermarkTS)
		}
	})
}

type scriptedEKlaim struct {
	mu       sync.Mutex
	attempts map[string]int
	fn       func(noSEP string, attempt int) (*eklaim.EKlaimGroupingResult, error)
}

func (s *scriptedEKlaim) GetClaimData(_ context.Context, noSEP string) (*eklaim.EKlaimGroupingResult, error) {
	s.mu.Lock()
	if s.attempts == nil {
		s.attempts = make(map[string]int)
	}
	s.attempts[noSEP]++
	att := s.attempts[noSEP]
	s.mu.Unlock()
	return s.fn(noSEP, att)
}

func (s *scriptedEKlaim) HealthCheck(_ context.Context) error { return nil }

func TestEngine_WorkerB_FailFastNonRetryableAndRetryTransient(t *testing.T) {
	store := newFakeStore()
	now := time.Now().UTC()
	_ = store.UpsertClaimFromSIMRS(context.Background(), simrs.SIMRSEpisode{NoSEP: "SEP-E2010", SIMRSUpdatedAt: now})
	_ = store.UpsertClaimFromSIMRS(context.Background(), simrs.SIMRSEpisode{NoSEP: "SEP-E2101", SIMRSUpdatedAt: now})
	_ = store.UpsertClaimFromSIMRS(context.Background(), simrs.SIMRSEpisode{NoSEP: "SEP-E2029", SIMRSUpdatedAt: now})
	_ = store.UpsertClaimFromSIMRS(context.Background(), simrs.SIMRSEpisode{NoSEP: "SEP-HTTP503", SIMRSUpdatedAt: now})

	prov := &scriptedEKlaim{
		fn: func(noSEP string, attempt int) (*eklaim.EKlaimGroupingResult, error) {
			switch noSEP {
			case "SEP-E2010":
				return nil, eklaim.ClassifyWSError(400, "E2010", "Klaim sudah final")
			case "SEP-E2101":
				return nil, eklaim.ClassifyWSError(400, "E2101", "Parameter tidak valid")
			case "SEP-E2029":
				if attempt < 3 {
					return nil, eklaim.ClassifyWSError(400, "E2029", "Server sibuk")
				}
				return &eklaim.EKlaimGroupingResult{NoSEP: noSEP, TarifINACBG: 4500000}, nil
			case "SEP-HTTP503":
				if attempt < 2 {
					return nil, eklaim.ClassifyHTTPStatusError(503)
				}
				return &eklaim.EKlaimGroupingResult{NoSEP: noSEP, TarifINACBG: 5500000}, nil
			default:
				return nil, nil
			}
		},
	}

	eng := NewEngine(store, simrs.NewMockAdapter(), prov, vklaim.NewMockAdapter(), EngineOptions{
		MaxRetries:  4,
		BaseBackoff: time.Millisecond,
	})

	res, err := eng.RunWorkerB(context.Background())
	if err != nil {
		t.Fatalf("RunWorkerB should finish batch with PARTIAL status, got err: %v", err)
	}
	if res.Status != "PARTIAL" || res.RecordsFetched != 4 || res.RecordsUpserted != 2 || res.RecordsFailed != 2 {
		t.Fatalf("unexpected RunWorkerB result: %+v", res)
	}
	if prov.attempts["SEP-E2010"] != 1 {
		t.Errorf("E2010 should fail-fast with 1 attempt, got %d", prov.attempts["SEP-E2010"])
	}
	if prov.attempts["SEP-E2101"] != 1 {
		t.Errorf("E2101 should fail-fast with 1 attempt, got %d", prov.attempts["SEP-E2101"])
	}
	if prov.attempts["SEP-E2029"] != 3 {
		t.Errorf("E2029 should retry until attempt 3, got %d", prov.attempts["SEP-E2029"])
	}
	if prov.attempts["SEP-HTTP503"] != 2 {
		t.Errorf("HTTP 503 should retry until attempt 2, got %d", prov.attempts["SEP-HTTP503"])
	}
}

type idrgSyncStoreStub struct {
	*fakeStore
}

func (s *idrgSyncStoreStub) SaveClaimIDRGFromEKlaim(_ context.Context, _ eklaim.EKlaimGroupingResult, _ string) error {
	return nil
}

func TestEngine_SyncClaimIDRG_ErrorClassification(t *testing.T) {
	store := &idrgSyncStoreStub{fakeStore: newFakeStore()}

	// 1. E2004 -> IDRGClaimNotFound, nil error
	engNotFound := NewEngine(store, nil, &flakyEKlaim{err: eklaim.ClassifyWSError(400, "E2004", "Not found")}, nil, EngineOptions{EnableIDRG: true})
	status, err := engNotFound.SyncClaimIDRG(context.Background(), "SEP-404", "")
	if err != nil || status != IDRGClaimNotFound {
		t.Fatalf("expected IDRGClaimNotFound with nil err, got status=%s err=%v", status, err)
	}

	// 2. Non-retryable E2010 -> wraps ErrIDRGUpstream + ErrNonRetryableWS + *EKlaimWSError
	engFailFast := NewEngine(store, nil, &flakyEKlaim{err: eklaim.ClassifyWSError(400, "E2010", "Klaim terkunci")}, nil, EngineOptions{EnableIDRG: true})
	_, err = engFailFast.SyncClaimIDRG(context.Background(), "SEP-2010", "")
	if !errors.Is(err, ErrIDRGUpstream) || !errors.Is(err, eklaim.ErrNonRetryableWS) {
		t.Fatalf("expected ErrIDRGUpstream wrapping ErrNonRetryableWS, got %v", err)
	}
	var wsErr *eklaim.EKlaimWSError
	if !errors.As(err, &wsErr) || wsErr.ErrorNo != "E2010" {
		t.Fatalf("expected EKlaimWSError with ErrorNo=E2010, got %+v", wsErr)
	}
}
