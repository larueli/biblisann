// Package discover looks for books to read or to get (ADR 0036): missing volumes of series, other
// books by authors the user grades highly and, when the operator configured a model and the user
// agreed, the model's picks. A book that is not on a shelf is proposed only when the catalogue
// knows it, except a missing volume, which the later volume on the shelf proves.
package discover
