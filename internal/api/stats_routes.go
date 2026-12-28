package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/library"
)

type statCount struct {
	ID     *uuid.UUID `json:"id,omitempty" doc:"Absent for a publisher or a format."`
	Name   string     `json:"name"`
	Copies int64      `json:"copies"`
}

type statValue struct {
	Price  priceBody `json:"price" doc:"Total paid for the copies priced in this currency."`
	Copies int64     `json:"copies"`
}

type libraryStatsBody struct {
	Copies     int64       `json:"copies"`
	Unpriced   int64       `json:"unpriced" doc:"Copies without a price."`
	Values     []statValue `json:"values" nullable:"false"`
	Authors    []statCount `json:"authors" nullable:"false"`
	Series     []statCount `json:"series" nullable:"false"`
	Publishers []statCount `json:"publishers" nullable:"false"`
	Formats    []statCount `json:"formats" nullable:"false"`
	Labels     []statCount `json:"labels" nullable:"false"`
}

func toStatCounts(in []library.Count) []statCount {
	out := []statCount{}
	for _, c := range in {
		out = append(out, statCount(c))
	}
	return out
}

func (s *Server) registerStats(a huma.API) {
	Register(a, huma.Operation{OperationID: "library-stats", Method: http.MethodGet, Path: "/v1/libraries/{id}/stats",
		Summary: "Figures about a library: top authors, series, publishers and labels, formats and value",
		Tags:    []string{"libraries"}}, PermLibraryRead,
		func(ctx context.Context, in *struct {
			ID uuid.UUID `path:"id"`
		}) (*struct{ Body libraryStatsBody }, error) {
			st, err := s.Library.Stats(ctx, in.ID)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			body := libraryStatsBody{Copies: st.Copies, Unpriced: st.Unpriced, Values: []statValue{},
				Authors: toStatCounts(st.Authors), Series: toStatCounts(st.Series), Publishers: toStatCounts(st.Publishers),
				Formats: toStatCounts(st.Formats), Labels: toStatCounts(st.Labels)}
			for _, v := range st.Values {
				body.Values = append(body.Values, statValue{Price: *toPrice(&v.Cents, &v.Currency), Copies: v.Copies})
			}
			return &struct{ Body libraryStatsBody }{body}, nil
		})
}
