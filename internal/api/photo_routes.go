package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/imaging"
)

// photoUpload is how long a photo may take to arrive.
const photoUpload = time.Minute

type spineBody struct {
	Title   string   `json:"title" doc:"As read by the model: check it, and show it as plain text."`
	Authors []string `json:"authors" nullable:"false"`
}

// registerPhoto exposes the reading of shelf photos (ADR 0036). Like discovery it is for the person
// themself, in the app: sending a photo out and spending the model are not for access tokens.
func (s *Server) registerPhoto(a huma.API) {
	session := func(ctx context.Context) error {
		if SessionFrom(ctx) == nil {
			return huma.Error403Forbidden("a browser session is required")
		}
		return nil
	}
	type shelfPhotoBody struct {
		ModelHost string `json:"model_host,omitempty" doc:"Where photos are sent; absent when the server reads no photos."`
	}
	Register(a, huma.Operation{OperationID: "get-shelf-photo", Method: http.MethodGet, Path: "/v1/shelf-photo",
		Summary: "Whether shelf photos can be read, and by which host", Tags: []string{"catalog"}}, PermAuthenticated,
		func(context.Context, *struct{}) (*struct{ Body shelfPhotoBody }, error) {
			var out shelfPhotoBody
			if s.Photo != nil {
				out.ModelHost = s.Photo.Host()
			}
			return &struct{ Body shelfPhotoBody }{out}, nil
		})
	type shelfBooksBody struct {
		Books []spineBody `json:"books" nullable:"false"`
	}
	Register(a, huma.Operation{OperationID: "read-shelf-photo", Method: http.MethodPost, Path: "/v1/libraries/{id}/shelf-photo",
		Summary: "Read the books on a photo of a shelf; nothing is added (limited per day; may take a minute)",
		Tags:    []string{"catalog"}, Errors: []int{403, 404, 409, 413, 422, 429, 502, 503},
		MaxBodyBytes: imaging.MaxInputBytes, BodyReadTimeout: photoUpload}, PermLibraryEdit,
		func(ctx context.Context, in *struct {
			ID      uuid.UUID `path:"id"`
			Host    string    `query:"host" required:"true" maxLength:"300" doc:"The model_host you were shown: the photo goes nowhere else."`
			RawBody []byte    `contentType:"image/jpeg"`
		}) (*struct{ Body shelfBooksBody }, error) {
			if err := session(ctx); err != nil {
				return nil, err
			}
			books, err := s.Photo.Read(ctx, in.ID, in.Host, in.RawBody)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := shelfBooksBody{Books: make([]spineBody, len(books))}
			for i, b := range books {
				out.Books[i] = spineBody{Title: b.Title, Authors: nonNil(b.Authors)}
			}
			return &struct{ Body shelfBooksBody }{out}, nil
		})
}
