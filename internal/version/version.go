package version

import "fmt"

var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String returns a concise human-readable version line.
func String() string {
	return fmt.Sprintf("media-check %s (commit %s, built %s)", Version, Commit, Date)
}
