package cmd

import "errors"

// errEmptyQuery is returned when a search is invoked without a query.
var errEmptyQuery = errors.New("no search query provided")
