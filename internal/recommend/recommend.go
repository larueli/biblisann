package recommend

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/larueli/biblisann/internal/authz"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
)

// Libraries tells which libraries the caller may read. *library.Service satisfies it.
type Libraries interface {
	ReadableLibraries(ctx context.Context) ([]uuid.UUID, error)
}

// Kinds of reason.
const (
	NextInSeries = "next_in_series"
	ToRead       = "to_read"
	LikedAuthor  = "liked_author"
	OnList       = "on_list"
	LikedLabel   = "liked_label"
	LongOnShelf  = "long_on_shelf"
)

const (
	likedGrade = 8 // out of 10
	longTime   = 365 * 24 * time.Hour
	maxLimit   = 50
)

// Reason is one thing that speaks for a suggestion; Name is the series, author, list or label.
type Reason struct {
	Kind string
	Name string
}

// Suggestion is an unread book of a library, with why it is suggested.
type Suggestion struct {
	WorkID     uuid.UUID
	InstanceID uuid.UUID
	LibraryID  uuid.UUID
	CoverID    *uuid.UUID
	Title      string
	Authors    []string
	Reasons    []Reason
	score      int
}

// Service computes suggestions.
type Service struct {
	q         *dbsqlc.Queries
	libraries Libraries
}

// NewService returns the service.
func NewService(pool *pgxpool.Pool, l Libraries) *Service {
	return &Service{q: dbsqlc.New(pool), libraries: l}
}

// Next returns the best unread books first. Books nothing speaks for are left out.
func (s *Service) Next(ctx context.Context, limit int) ([]Suggestion, error) {
	p, err := authz.From(ctx)
	if err != nil {
		return nil, err
	}
	readable, err := s.libraries.ReadableLibraries(ctx)
	if err != nil {
		return nil, err
	}
	if len(readable) == 0 {
		return []Suggestion{}, nil
	}
	rows, err := s.q.UnreadWorks(ctx, dbsqlc.UnreadWorksParams{Libraries: readable, UserID: p.UserID, LikedGrade: likedGrade})
	if err != nil {
		return nil, fmt.Errorf("recommend: unread works: %w", err)
	}
	// The next volume of a series is the first unread one past what the user has reached.
	next := map[uuid.UUID]float64{}
	for _, r := range rows {
		if r.SeriesID != nil && r.SeriesPosition != nil && r.Reached >= 0 && *r.SeriesPosition > r.Reached {
			if best, seen := next[*r.SeriesID]; !seen || *r.SeriesPosition < best {
				next[*r.SeriesID] = *r.SeriesPosition
			}
		}
	}
	out := []Suggestion{}
	for _, r := range rows {
		c := Suggestion{WorkID: r.WorkID, InstanceID: r.InstanceID, LibraryID: r.LibraryID, CoverID: r.CoverID,
			Title: r.Title, Authors: r.Authors}
		add := func(points int, kind, name string) {
			c.score += points
			c.Reasons = append(c.Reasons, Reason{Kind: kind, Name: name})
		}
		if r.SeriesID != nil && r.SeriesPosition != nil {
			if best, ok := next[*r.SeriesID]; ok {
				if *r.SeriesPosition > best {
					continue // not before the volumes that come first
				}
				if *r.SeriesPosition == best {
					add(100, NextInSeries, r.SeriesName)
				}
			}
		}
		if r.Status == "to_read" {
			add(60, ToRead, "")
		}
		if r.LikedAuthor != "" {
			add(40, LikedAuthor, r.LikedAuthor)
		}
		if r.ListName != "" {
			add(30, OnList, r.ListName)
		}
		if r.LikedLabel != "" {
			add(20, LikedLabel, r.LikedLabel)
		}
		if time.Since(r.Since) > longTime {
			add(10, LongOnShelf, "")
		}
		if c.score > 0 {
			out = append(out, c)
		}
	}
	// Rows arrive by title: a stable sort keeps that order between equals.
	slices.SortStableFunc(out, func(a, b Suggestion) int { return cmp.Compare(b.score, a.score) })
	return out[:min(len(out), min(max(limit, 1), maxLimit))], nil
}
