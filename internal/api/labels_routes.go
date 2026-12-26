package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/labels"
)

type labelBody struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	Color     string     `json:"color" enum:"gray,red,orange,amber,green,teal,blue,purple,pink"`
	LibraryID *uuid.UUID `json:"library_id,omitempty" doc:"The library that shares it. Absent: private to you."`
}

func toLabelBodies(in []labels.Label) []labelBody {
	out := make([]labelBody, len(in))
	for i, l := range in {
		out[i] = labelBody{ID: l.ID, Name: l.Name, Color: l.Color, LibraryID: l.LibraryID}
	}
	return out
}

// LabelTargetPath is a label and the thing a request puts it on. Exported: an unexported embedded
// type would be left out of the API description.
type LabelTargetPath struct {
	ID       uuid.UUID `path:"id"`
	Kind     string    `path:"kind" enum:"works,authors,series,places,lists"`
	TargetID uuid.UUID `path:"target_id"`
}

func (s *Server) registerLabels(a huma.API) {
	Register(a, huma.Operation{OperationID: "list-labels", Method: http.MethodGet, Path: "/v1/labels",
		Summary: "Your labels and those of the libraries you read", Tags: []string{"labels"}}, PermAuthenticated,
		func(ctx context.Context, _ *struct{}) (*struct{ Body []labelBody }, error) {
			found, err := s.Labels.List(ctx)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return &struct{ Body []labelBody }{toLabelBodies(found)}, nil
		})
	Register(a, huma.Operation{OperationID: "create-label", Method: http.MethodPost, Path: "/v1/labels",
		Summary: "Create a label, shared in a library or private to you",
		Tags:    []string{"labels"}, DefaultStatus: http.StatusCreated, Errors: []int{403, 404, 409, 422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			Body struct {
				Name      string     `json:"name" minLength:"1" maxLength:"100"`
				Color     string     `json:"color" enum:"gray,red,orange,amber,green,teal,blue,purple,pink"`
				LibraryID *uuid.UUID `json:"library_id,omitempty" doc:"Share it in this library. Omit for a private label."`
			}
		}) (*struct{ Body labelBody }, error) {
			l, err := s.Labels.Create(ctx, in.Body.Name, in.Body.Color, in.Body.LibraryID)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return &struct{ Body labelBody }{toLabelBodies([]labels.Label{l})[0]}, nil
		})
	Register(a, huma.Operation{OperationID: "update-label", Method: http.MethodPatch, Path: "/v1/labels/{id}",
		Summary: "Rename or recolour a label",
		Tags:    []string{"labels"}, DefaultStatus: http.StatusNoContent, Errors: []int{403, 404, 409, 422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ID   uuid.UUID `path:"id"`
			Body struct {
				Name  *string `json:"name,omitempty" minLength:"1" maxLength:"100"`
				Color *string `json:"color,omitempty" enum:"gray,red,orange,amber,green,teal,blue,purple,pink"`
			}
		}) (*struct{}, error) {
			return nil, mapError(s.Log, s.Labels.Update(ctx, in.ID, in.Body.Name, in.Body.Color))
		})
	Register(a, huma.Operation{OperationID: "delete-label", Method: http.MethodDelete, Path: "/v1/labels/{id}",
		Summary: "Delete a label and take it off everything",
		Tags:    []string{"labels"}, DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ID uuid.UUID `path:"id"`
		}) (*struct{}, error) {
			return nil, mapError(s.Log, s.Labels.Delete(ctx, in.ID))
		})

	const target = "/v1/labels/{id}/targets/{kind}/{target_id}"
	Register(a, huma.Operation{OperationID: "apply-label", Method: http.MethodPut, Path: target,
		Summary:     "Put a label on a book (work), author, series, place or list",
		Description: "A label on a work covers all its editions and copies. A shared label goes on what its library holds; a private one on anything you can see. Safe to repeat.",
		Tags:        []string{"labels"}, DefaultStatus: http.StatusNoContent, Errors: []int{403, 404, 422}}, PermAuthenticated,
		func(ctx context.Context, in *LabelTargetPath) (*struct{}, error) {
			return nil, mapError(s.Log, s.Labels.Apply(ctx, in.ID, labels.Kind(in.Kind), in.TargetID))
		})
	Register(a, huma.Operation{OperationID: "remove-label", Method: http.MethodDelete, Path: target,
		Summary: "Take a label off something", Description: "Safe to repeat.",
		Tags: []string{"labels"}, DefaultStatus: http.StatusNoContent, Errors: []int{403, 404, 422}}, PermAuthenticated,
		func(ctx context.Context, in *LabelTargetPath) (*struct{}, error) {
			return nil, mapError(s.Log, s.Labels.Remove(ctx, in.ID, labels.Kind(in.Kind), in.TargetID))
		})
	Register(a, huma.Operation{OperationID: "list-target-labels", Method: http.MethodGet, Path: "/v1/targets/{kind}/{target_id}/labels",
		Summary: "The labels you can see on a book (work), author, series, place or list",
		Tags:    []string{"labels"}, Errors: []int{403, 404, 422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			Kind     string    `path:"kind" enum:"works,authors,series,places,lists"`
			TargetID uuid.UUID `path:"target_id"`
		}) (*struct{ Body []labelBody }, error) {
			found, err := s.Labels.On(ctx, labels.Kind(in.Kind), in.TargetID)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return &struct{ Body []labelBody }{toLabelBodies(found)}, nil
		})
}
