package output

import (
	"encoding/json"
	"fmt"
	"os"

	"cc-search/model"
)

func printSessionsJSON(sessions []model.Session) error {
	// Always emit a valid JSON array, never null.
	if sessions == nil {
		sessions = []model.Session{}
	}
	b, err := json.MarshalIndent(sessions, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, string(b))
	return nil
}

func printSearchResultsJSON(rows []SearchRow) error {
	if rows == nil {
		rows = []SearchRow{}
	}
	b, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, string(b))
	return nil
}
