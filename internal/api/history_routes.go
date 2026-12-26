package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/reading"
)

// CopyRef points at a copy of the book the caller may see, to show its cover and open its page.
type CopyRef struct {
	InstanceID *uuid.UUID `json:"instance_id,omitempty" doc:"A copy of the book in one of my libraries."`
	CoverID    *uuid.UUID `json:"cover_id,omitempty"`
}

func refTo(copies map[uuid.UUID]library.Copy, workID uuid.UUID) CopyRef {
	c, ok := copies[workID]
	if !ok {
		return CopyRef{}
	}
	return CopyRef{InstanceID: &c.InstanceID, CoverID: c.CoverID}
}

// EntryBody is one entry of my reading history.
type EntryBody struct {
	ID         uuid.UUID `json:"id"`
	WorkID     uuid.UUID `json:"work_id"`
	Status     string    `json:"status" enum:"reading,read,abandoned"`
	StartedOn  *Date     `json:"started_on,omitempty"`
	FinishedOn *Date     `json:"finished_on,omitempty"`
}

func toEntryBody(e dbsqlc.Reading) EntryBody {
	return EntryBody{e.ID, e.WorkID, e.Status, toDate(e.StartedOn), toDate(e.FinishedOn)}
}

type historyItem struct {
	EntryBody
	Title   string   `json:"title"`
	Authors []string `json:"authors" nullable:"false"`
	CopyRef
}

type historyBody struct {
	Items      []historyItem `json:"items" nullable:"false"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

type entryDates struct {
	StartedOn  *Date `json:"started_on,omitempty"`
	FinishedOn *Date `json:"finished_on,omitempty"`
}

// registerHistory serves the reading history (ADR 0033). Every operation is limited to the
// caller's own entries.
func (s *Server) registerHistory(a huma.API) {
	type entryPath struct {
		ID uuid.UUID `path:"id"`
	}
	Register(a, huma.Operation{OperationID: "list-readings", Method: http.MethodGet, Path: "/v1/me/readings",
		Summary: "My reading history, newest first", Tags: []string{"reading"}, Errors: []int{422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			Status string    `query:"status" enum:"reading,read,abandoned,"`
			Year   int       `query:"year" minimum:"0" maximum:"9999" doc:"Year of the finish date."`
			WorkID uuid.UUID `query:"work_id"`
			Cursor string    `query:"cursor" maxLength:"200"`
			Limit  int       `query:"limit" minimum:"1" maximum:"200" default:"50"`
		}) (*struct{ Body historyBody }, error) {
			q := reading.HistoryInput{Status: in.Status, Year: in.Year, Cursor: in.Cursor, Limit: in.Limit}
			if in.WorkID != uuid.Nil {
				q.WorkID = &in.WorkID
			}
			page, err := s.Reading.History(ctx, q)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			works := make([]uuid.UUID, len(page.Items))
			for i, r := range page.Items {
				works[i] = r.WorkID
			}
			copies, err := s.Library.CopiesOfWorks(ctx, works)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := historyBody{Items: make([]historyItem, len(page.Items)), NextCursor: page.NextCursor}
			for i, r := range page.Items {
				out.Items[i] = historyItem{EntryBody{r.ID, r.WorkID, r.Status, toDate(r.StartedOn), toDate(r.FinishedOn)},
					r.Title, nonNil(r.Authors), refTo(copies, r.WorkID)}
			}
			return &struct{ Body historyBody }{out}, nil
		})
	Register(a, huma.Operation{OperationID: "add-reading", Method: http.MethodPost, Path: "/v1/works/{id}/readings",
		Summary: "Record a past reading", Tags: []string{"reading"}, DefaultStatus: http.StatusCreated, Errors: []int{404, 422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ID   uuid.UUID `path:"id" doc:"Work ID."`
			Body struct {
				Status     string `json:"status" enum:"read,abandoned"`
				StartedOn  *Date  `json:"started_on,omitempty"`
				FinishedOn *Date  `json:"finished_on,omitempty"`
			}
		}) (*struct{ Body EntryBody }, error) {
			e, err := s.Reading.AddReading(ctx, in.ID, in.Body.Status, toTime(in.Body.StartedOn), toTime(in.Body.FinishedOn))
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return &struct{ Body EntryBody }{toEntryBody(e)}, nil
		})
	Register(a, huma.Operation{OperationID: "update-reading", Method: http.MethodPut, Path: "/v1/me/readings/{id}",
		Summary: "Replace the dates of a reading", Tags: []string{"reading"}, Errors: []int{404, 422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ID   uuid.UUID `path:"id"`
			Body entryDates
		}) (*struct{ Body EntryBody }, error) {
			e, err := s.Reading.UpdateReading(ctx, in.ID, toTime(in.Body.StartedOn), toTime(in.Body.FinishedOn))
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return &struct{ Body EntryBody }{toEntryBody(e)}, nil
		})
	Register(a, huma.Operation{OperationID: "delete-reading", Method: http.MethodDelete, Path: "/v1/me/readings/{id}",
		Summary: "Delete a reading", Tags: []string{"reading"}, DefaultStatus: http.StatusNoContent, Errors: []int{404}}, PermAuthenticated,
		func(ctx context.Context, in *entryPath) (*struct{}, error) {
			return nil, mapError(s.Log, s.Reading.DeleteReading(ctx, in.ID))
		})
}
