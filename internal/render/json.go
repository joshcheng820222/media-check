package render

import (
	"encoding/json"
	"io"
)

// JSON writes a formatted JSON representation of the Report.
func JSON(w io.Writer, rep Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(rep)
}
