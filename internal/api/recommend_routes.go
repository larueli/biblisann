package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type reasonBody struct {
	Kind string `json:"kind" enum:"next_in_series,to_read,liked_author,on_list,liked_label,long_on_shelf"`
	Name string `json:"name,omitempty" doc:"The series, author, list or label."`
}

type suggestionBody struct {
	WorkID     uuid.UUID    `json:"work_id"`
	InstanceID uuid.UUID    `json:"instance_id"`
	LibraryID  uuid.UUID    `json:"library_id"`
	CoverID    *uuid.UUID   `json:"cover_id,omitempty"`
	Title      string       `json:"title"`
	Authors    []string     `json:"authors" nullable:"false"`
	Reasons    []reasonBody `json:"reasons" nullable:"false"`
}

func (s *Server) registerRecommendations(a huma.API) {
	Register(a, huma.Operation{OperationID: "list-recommendations", Method: http.MethodGet, Path: "/v1/recommendations",
		Summary: "What to read next among your unread books, and why",
		Tags:    []string{"recommendations"}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			Limit int `query:"limit" minimum:"1" maximum:"50" default:"10"`
		}) (*struct{ Body []suggestionBody }, error) {
			found, err := s.Recommend.Next(ctx, in.Limit)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := make([]suggestionBody, len(found))
			for i, f := range found {
				out[i] = suggestionBody{WorkID: f.WorkID, InstanceID: f.InstanceID, LibraryID: f.LibraryID, CoverID: f.CoverID,
					Title: f.Title, Authors: nonNil(f.Authors), Reasons: make([]reasonBody, len(f.Reasons))}
				for j, r := range f.Reasons {
					out[i].Reasons[j] = reasonBody(r)
				}
			}
			return &struct{ Body []suggestionBody }{out}, nil
		})
}
