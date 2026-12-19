// Package filestore keeps reports as JSON files on disk:
//
//	<dir>/reports/<first two id chars>/<id>.json
//
// Writes are atomic (temp file + rename), so a crash never leaves half a report.
// It needs no database, which is enough for a single-instance deployment;
// a SQL adapter can implement the same usecase.ReportRepo interface later.
package filestore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
	"github.com/hardcheck-dev/hardcheck/pkg/shortid"
)

// Repo is a filesystem-backed ReportRepo.
type Repo struct {
	root string
}

// envelope is the on-disk format.
type envelope struct {
	ID        string          `json:"id"`
	CreatedAt time.Time       `json:"created_at"`
	ExpiresAt time.Time       `json:"expires_at"`
	Report    json.RawMessage `json:"report"`
}

// New opens (and creates if needed) a store under dir.
func New(dir string) (*Repo, error) {
	root := filepath.Join(dir, "reports")
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("filestore: create %s: %w", root, err)
	}
	return &Repo{root: root}, nil
}

func (r *Repo) path(id string) (string, error) {
	if !shortid.Valid(id) {
		return "", entity.ErrNotFound
	}
	return filepath.Join(r.root, id[:2], id+".json"), nil
}

// Save writes the report atomically.
func (r *Repo) Save(ctx context.Context, rep entity.StoredReport) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p, err := r.path(rep.ID)
	if err != nil {
		return fmt.Errorf("filestore: invalid id %q", rep.ID)
	}
	data, err := json.Marshal(envelope{ID: rep.ID, CreatedAt: rep.CreatedAt, ExpiresAt: rep.ExpiresAt, Report: rep.Payload})
	if err != nil {
		return fmt.Errorf("filestore: encode %s: %w", rep.ID, err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return fmt.Errorf("filestore: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if err != nil {
		return fmt.Errorf("filestore: %w", err)
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("filestore: write %s: %w", rep.ID, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("filestore: sync %s: %w", rep.ID, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("filestore: %w", err)
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		return fmt.Errorf("filestore: rename %s: %w", rep.ID, err)
	}
	return nil
}

// Get reads a report by id.
func (r *Repo) Get(ctx context.Context, id string) (entity.StoredReport, error) {
	if err := ctx.Err(); err != nil {
		return entity.StoredReport{}, err
	}
	p, err := r.path(id)
	if err != nil {
		return entity.StoredReport{}, err
	}
	env, err := readEnvelope(p)
	if err != nil {
		return entity.StoredReport{}, err
	}
	rep, _, err := entity.ParseReport(env.Report)
	if err != nil {
		return entity.StoredReport{}, fmt.Errorf("filestore: corrupted report %s: %w", id, err)
	}
	return entity.StoredReport{ID: env.ID, CreatedAt: env.CreatedAt, ExpiresAt: env.ExpiresAt, Payload: env.Report, Report: rep}, nil
}

func readEnvelope(p string) (envelope, error) {
	data, err := os.ReadFile(p) //nolint:gosec // p is built from a validated id under the store root
	if errors.Is(err, fs.ErrNotExist) {
		return envelope{}, entity.ErrNotFound
	}
	if err != nil {
		return envelope{}, fmt.Errorf("filestore: read: %w", err)
	}
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return envelope{}, fmt.Errorf("filestore: decode %s: %w", filepath.Base(p), err)
	}
	return env, nil
}

// DeleteExpired walks the store and removes expired reports and stale temp files.
func (r *Repo) DeleteExpired(ctx context.Context, now time.Time) (int, error) {
	n := 0
	err := filepath.WalkDir(r.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".tmp-") {
			if info, err := d.Info(); err == nil && now.Sub(info.ModTime()) > time.Hour {
				_ = os.Remove(p)
			}
			return nil
		}
		if !strings.HasSuffix(name, ".json") {
			return nil
		}
		env, err := readEnvelope(p)
		if err != nil {
			return nil // a broken file must not stop the cleanup
		}
		if !env.ExpiresAt.IsZero() && !now.Before(env.ExpiresAt) {
			if err := os.Remove(p); err == nil {
				n++
			}
		}
		return nil
	})
	return n, err
}
