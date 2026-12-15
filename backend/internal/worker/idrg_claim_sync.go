package worker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
)

type IDRGClaimSyncStatus string

const (
	IDRGClaimSynced   IDRGClaimSyncStatus = "SYNCED"
	IDRGNoResult      IDRGClaimSyncStatus = "NO_RESULT"
	IDRGUngroupable   IDRGClaimSyncStatus = "UNGROUPABLE"
	IDRGClaimNotFound IDRGClaimSyncStatus = "CLAIM_NOT_FOUND"
)

var (
	ErrEKlaimSyncBusy = errors.New("E-Klaim sync in progress")
	ErrIDRGUpstream   = errors.New("E-Klaim iDRG request failed")
)

type idrgClaimSyncStore interface {
	SaveClaimIDRGFromEKlaim(ctx context.Context, res eklaim.EKlaimGroupingResult, smfScope string) error
}

type bpjsClaimStatusStore interface {
	UpdateBPJSClaimStatus(ctx context.Context, noSEP, status, smfScope string) error
}

// SyncClaimStatus calls the optional read-only E-Klaim get_claim_status WS method
// and persists the resulting BPJS status into claims.bpjs_claim_status.
func (e *Engine) SyncClaimStatus(ctx context.Context, noSEP, smfScope string) (*eklaim.EKlaimClaimStatus, error) {
	statusProv, ok := e.eklaim.(eklaim.EKlaimStatusProvider)
	store, storeOK := e.store.(bpjsClaimStatusStore)
	if !ok || !storeOK {
		return nil, ErrWorkerDisabled
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if locker, ok := e.store.(EKlaimSyncLocker); ok {
		unlock, locked, err := locker.TryLockEKlaimSync(ctx)
		if err != nil {
			return nil, err
		}
		if !locked {
			return nil, ErrEKlaimSyncBusy
		}
		defer unlock()
	}

	st, err := statusProv.GetClaimStatus(ctx, noSEP)
	if errors.Is(err, eklaim.ErrClaimNotFound) {
		return nil, eklaim.ErrClaimNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrIDRGUpstream, err)
	}
	if st != nil && strings.TrimSpace(st.Status) != "" {
		if err := store.UpdateBPJSClaimStatus(ctx, noSEP, st.Status, smfScope); err != nil {
			return nil, err
		}
	}
	return st, nil
}

// SyncClaimIDRG fetches an existing grouper result for a single authorized SEP.
func (e *Engine) SyncClaimIDRG(ctx context.Context, noSEP, smfScope string) (IDRGClaimSyncStatus, error) {
	store, ok := e.store.(idrgClaimSyncStore)
	if !ok || e.eklaim == nil || !e.opts.EnableIDRG {
		return "", ErrWorkerDisabled
	}

	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	if locker, ok := e.store.(EKlaimSyncLocker); ok {
		unlock, locked, err := locker.TryLockEKlaimSync(ctx)
		if err != nil {
			return "", err
		}
		if !locked {
			return "", ErrEKlaimSyncBusy
		}
		defer unlock()
	}

	result, err := e.eklaim.GetClaimData(ctx, noSEP)
	if errors.Is(err, eklaim.ErrClaimNotFound) {
		return IDRGClaimNotFound, nil
	}
	if err != nil {
		var wsErr *eklaim.EKlaimWSError
		if errors.As(err, &wsErr) && errors.Is(err, eklaim.ErrNonRetryableWS) {
			if wsErr.ErrorNo != "" {
				return "", fmt.Errorf("%w (%s): %w", ErrIDRGUpstream, wsErr.ErrorNo, err)
			}
			return "", fmt.Errorf("%w (HTTP %d): %w", ErrIDRGUpstream, wsErr.MetaCode, err)
		}
		return "", fmt.Errorf("%w: %w", ErrIDRGUpstream, err)
	}
	if result != nil && result.NoSEP != noSEP {
		return "", ErrIDRGUpstream
	}
	if result == nil {
		return IDRGNoResult, nil
	}
	hasIDRG := result.IDRGFromEKlaim && result.IDRGCode != nil && strings.TrimSpace(*result.IDRGCode) != ""
	if hasIDRG || !result.Coding.Empty() {
		if err := store.SaveClaimIDRGFromEKlaim(ctx, *result, smfScope); err != nil {
			return "", err
		}
	}
	if result.Coding.IDRG.Ungroupable() {
		return IDRGUngroupable, nil
	}
	if !hasIDRG {
		return IDRGNoResult, nil
	}
	return IDRGClaimSynced, nil
}
