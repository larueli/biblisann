// Package covercheck finds covers whose database row has no file in the cover storage (local
// directory or S3 bucket): a lost disk, a bucket emptied by hand, or an import whose best-effort
// file write failed. The weekly job can also recover files; the on-demand check reports only.
package covercheck

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/imaging"
	"github.com/larueli/biblisann/internal/storage"
)

// CandidateSource fetches an original provider image, subject to provider and HTTP policies.
type CandidateSource interface {
	RecoveryCover(ctx context.Context, editionID uuid.UUID, isbn13, provider string) ([]byte, error)
}

// Repair checks missing cover files, restoring matching provider images or rebuilding thumbnails.
// Failed and unavailable candidates are left missing and reported. Work is bounded per run.
func Repair(ctx context.Context, pool *pgxpool.Pool, covers storage.Store, log *slog.Logger, source CandidateSource) (Report, error) {
	lister, ok := covers.(storage.Lister)
	if !ok {
		return Report{}, errors.New("covercheck: the cover storage cannot list its keys")
	}
	keys, err := lister.List(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("covercheck: list files: %w", err)
	}
	present := make(map[string]bool, len(keys))
	for _, key := range keys {
		present[key] = true
	}
	q := dbsqlc.New(pool)
	rows, err := q.CoversForFileCheck(ctx, GraceHours)
	if err != nil {
		return Report{}, fmt.Errorf("covercheck: list covers: %w", err)
	}
	attempts, thumbnailAttempts, repairs, recovered := 0, 0, 0, 0
	// Rotate the starting position so repeatedly unavailable sources do not starve later covers.
	start := 0
	if len(rows) > 0 {
		offset, err := rand.Int(rand.Reader, big.NewInt(int64(len(rows))))
		if err != nil {
			return Report{}, fmt.Errorf("covercheck: random recovery order: %w", err)
		}
		start = int(offset.Int64())
	}
	candidatesByCover := make(map[uuid.UUID][]dbsqlc.CoverRecoveryCandidatesRow)
	if source != nil {
		ids := make([]uuid.UUID, 0, min(500, len(rows)))
		for i := range rows {
			c := rows[(start+i)%len(rows)]
			if c.Editions > 0 && !present[hex.EncodeToString(c.Sha256)] {
				ids = append(ids, c.ID)
				if len(ids) == 500 {
					break
				}
			}
		}
		if len(ids) > 0 {
			candidates, err := q.CoverRecoveryCandidates(ctx, ids)
			if err != nil {
				return Report{}, fmt.Errorf("covercheck: recovery candidates: %w", err)
			}
			for _, candidate := range candidates {
				if candidate.CoverID != nil {
					candidatesByCover[*candidate.CoverID] = append(candidatesByCover[*candidate.CoverID], candidate)
				}
			}
		}
	}
	for i := range rows {
		c := rows[(start+i)%len(rows)]
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		if c.Editions == 0 {
			continue
		}
		key := hex.EncodeToString(c.Sha256)
		if present[key] && !present[key+".thumb"] && thumbnailAttempts < 500 {
			thumbnailAttempts++
			if thumbnailFromFull(ctx, covers, key) == nil {
				present[key+".thumb"] = true
				repairs++
			}
		}
		if present[key] || source == nil || attempts >= 50 {
			continue
		}
		for _, candidate := range candidatesByCover[c.ID] {
			var provenance struct {
				Cover struct {
					Provider string `json:"provider"`
				} `json:"cover"`
			}
			if candidate.Isbn13 == nil || json.Unmarshal(candidate.Provenance, &provenance) != nil || provenance.Cover.Provider == "" {
				continue
			}
			if attempts >= 50 {
				break
			}
			if attempts > 0 {
				timer := time.NewTimer(time.Second)
				select {
				case <-ctx.Done():
					timer.Stop()
					return Report{}, ctx.Err()
				case <-timer.C:
				}
			}
			attempts++
			data, err := source.RecoveryCover(ctx, candidate.ID, *candidate.Isbn13, provenance.Cover.Provider)
			if err != nil {
				log.WarnContext(ctx, "cover recovery lookup failed", "cover", c.ID, "provider", provenance.Cover.Provider)
				continue
			}
			img, err := imaging.Process(data)
			if err != nil {
				continue
			}
			sum := sha256.Sum256(img.Full)
			if hex.EncodeToString(sum[:]) != key {
				continue
			}
			if err := covers.Put(ctx, key, img.Full); err != nil {
				return Report{}, fmt.Errorf("covercheck: restore file: %w", err)
			}
			if !present[key+".thumb"] {
				if err := covers.Put(ctx, key+".thumb", img.Thumb); err != nil {
					return Report{}, fmt.Errorf("covercheck: restore thumbnail: %w", err)
				}
			}
			present[key], present[key+".thumb"] = true, true
			recovered++
			break
		}
	}
	if recovered > 0 || repairs > 0 {
		log.InfoContext(ctx, "cover files recovered", "full", recovered, "thumbnails", repairs)
	}
	return Run(ctx, pool, covers, log)
}

func thumbnailFromFull(ctx context.Context, covers storage.Store, key string) error {
	r, err := covers.Open(ctx, key)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(r, imaging.MaxInputBytes+1))
	_ = r.Close()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != key {
		return errors.New("covercheck: full image hash mismatch")
	}
	img, err := imaging.Process(data)
	if err != nil {
		return err
	}
	return covers.Put(ctx, key+".thumb", img.Thumb)
}

// GraceHours is how long a new cover row may wait for its file (imports store files after the
// database commit).
const GraceHours = 1

// maxLogged bounds the warnings of one run; the report still counts everything.
const maxLogged = 50

// Report counts what a run found.
type Report struct {
	Checked      int   // covers whose files were looked up
	MissingFull  int   // covers without their full-size file
	MissingThumb int   // covers without their thumbnail
	Editions     int64 // editions that show a cover with a missing file
}

// Missing reports whether any file is missing.
func (r Report) Missing() bool { return r.MissingFull > 0 || r.MissingThumb > 0 }

func (r Report) String() string {
	return fmt.Sprintf("checked=%d missing_full=%d missing_thumb=%d editions_affected=%d", r.Checked, r.MissingFull, r.MissingThumb, r.Editions)
}

// Run compares the covers table with the keys the store holds. The store must be able to list its
// keys (both backends can). One listing is cheaper than one lookup per cover on S3.
func Run(ctx context.Context, pool *pgxpool.Pool, covers storage.Store, log *slog.Logger) (Report, error) {
	lister, ok := covers.(storage.Lister)
	if !ok {
		return Report{}, errors.New("covercheck: the cover storage cannot list its keys")
	}
	keys, err := lister.List(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("covercheck: list files: %w", err)
	}
	present := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		present[k] = struct{}{}
	}
	rows, err := dbsqlc.New(pool).CoversForFileCheck(ctx, GraceHours)
	if err != nil {
		return Report{}, fmt.Errorf("covercheck: list covers: %w", err)
	}
	var r Report
	logged := 0
	for _, c := range rows {
		r.Checked++
		key := hex.EncodeToString(c.Sha256)
		_, full := present[key]
		_, thumb := present[key+".thumb"]
		if full && thumb {
			continue
		}
		if !full {
			r.MissingFull++
		}
		if !thumb {
			r.MissingThumb++
		}
		r.Editions += c.Editions
		if logged < maxLogged {
			logged++
			log.WarnContext(ctx, "cover file missing", "cover", c.ID, "sha256", key, "full", !full, "thumb", !thumb, "editions", c.Editions)
		}
	}
	return r, nil
}
