package render

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/joshcheng820222/media-check/internal/checks"
	"github.com/joshcheng820222/media-check/internal/httpclient"
	"github.com/joshcheng820222/media-check/internal/netinfo"
)

// FamilyReport holds the netinfo and group results for one IP address family.
type FamilyReport struct {
	Family  httpclient.Family    `json:"family"`
	NetInfo netinfo.Info         `json:"netinfo"`
	Groups  []checks.GroupResult `json:"groups,omitempty"`
	Skipped bool                 `json:"skipped,omitempty"`
	Note    string               `json:"note,omitempty"`
}

// Report is the top-level structured output for a media-check run.
type Report struct {
	Version   string         `json:"version"`
	Timestamp time.Time      `json:"timestamp"`
	ElapsedMS int64          `json:"elapsed_ms"`
	Families  []FamilyReport `json:"families"`
}

const (
	ansiReset   = "\033[0m"
	ansiBold    = "\033[1m"
	ansiDim     = "\033[2m"
	ansiRed     = "\033[31m"
	ansiGreen   = "\033[32m"
	ansiYellow  = "\033[33m"
	ansiCyan    = "\033[36m"
	ansiMagenta = "\033[35m"
)

type styler struct {
	color bool
}

func (s styler) wrap(code, text string) string {
	if !s.color || text == "" {
		return text
	}
	return code + text + ansiReset
}

// Terminal renders a Report as aligned, optionally colored terminal output.
func Terminal(w io.Writer, rep Report, useColor bool) error {
	st := styler{color: useColor}

	fmt.Fprintf(w, "%s  %s\n",
		st.wrap(ansiBold+ansiCyan, "media-check "+rep.Version),
		st.wrap(ansiDim, rep.Timestamp.Format("2006-01-02 15:04:05 MST")),
	)

	var totalUnlocked, totalOriginals, totalUnavailable, totalUnsupported, totalBlocked, totalOther int

	for _, fam := range rep.Families {
		title := "IPv4"
		if fam.Family == httpclient.FamilyIPv6 {
			title = "IPv6"
		}
		fmt.Fprintf(w, "\n%s\n", st.wrap(ansiBold+ansiCyan, "== "+title+" =="))

		if fam.Skipped {
			note := fam.Note
			if note == "" {
				note = "Not available (skipped)"
			}
			fmt.Fprintf(w, "  %s\n", st.wrap(ansiDim, note))
			continue
		}

		renderNetInfo(w, st, fam.NetInfo)

		for _, g := range fam.Groups {
			fmt.Fprintf(w, "\n  %s\n", st.wrap(ansiBold, "["+g.Title+"]"))
			for _, r := range g.Results {
				switch r.Status {
				case checks.StatusUnlocked:
					totalUnlocked++
				case checks.StatusOriginals:
					totalOriginals++
				case checks.StatusUnavailable:
					totalUnavailable++
				case checks.StatusUnsupported:
					totalUnsupported++
				case checks.StatusBlocked:
					totalBlocked++
				default:
					totalOther++
				}

				statusText, colorCode := formatStatus(r.Status, r.Region)
				paddedStatus := padRight(statusText, 20)
				coloredStatus := st.wrap(colorCode, paddedStatus)

				detailCol := ""
				if r.Detail != "" {
					detailCol = st.wrap(ansiDim, padRight(r.Detail, 26))
				} else {
					detailCol = strings.Repeat(" ", 26)
				}

				latencyCol := st.wrap(ansiDim, fmt.Sprintf("%4dms", r.LatencyMS))
				fmt.Fprintf(w, "    %-20s %s %s %s\n", r.Name, coloredStatus, detailCol, latencyCol)
			}
		}
	}

	parts := []string{}
	if totalUnlocked > 0 {
		parts = append(parts, st.wrap(ansiGreen, fmt.Sprintf("%d unlocked", totalUnlocked)))
	}
	if totalOriginals > 0 {
		parts = append(parts, st.wrap(ansiYellow, fmt.Sprintf("%d originals", totalOriginals)))
	}
	if totalUnavailable > 0 {
		parts = append(parts, st.wrap(ansiRed, fmt.Sprintf("%d unavailable", totalUnavailable)))
	}
	if totalUnsupported > 0 {
		parts = append(parts, st.wrap(ansiRed, fmt.Sprintf("%d unsupported", totalUnsupported)))
	}
	if totalBlocked > 0 {
		parts = append(parts, st.wrap(ansiMagenta, fmt.Sprintf("%d blocked", totalBlocked)))
	}
	if totalOther > 0 {
		parts = append(parts, st.wrap(ansiYellow, fmt.Sprintf("%d error/unexpected", totalOther)))
	}

	elapsed := fmt.Sprintf("%.2fs", float64(rep.ElapsedMS)/1000.0)
	if len(parts) > 0 {
		fmt.Fprintf(w, "\n%s %s %s %s\n",
			st.wrap(ansiBold, "Summary:"),
			strings.Join(parts, st.wrap(ansiDim, " · ")),
			st.wrap(ansiDim, "·"),
			st.wrap(ansiDim, elapsed),
		)
	} else {
		fmt.Fprintf(w, "\n%s %s\n", st.wrap(ansiBold, "Elapsed:"), st.wrap(ansiDim, elapsed))
	}

	return nil
}

func renderNetInfo(w io.Writer, st styler, ni netinfo.Info) {
	if !ni.Available {
		msg := "Unavailable"
		if ni.Error != "" {
			msg += " (" + ni.Error + ")"
		}
		fmt.Fprintf(w, "  %-11s : %s\n", "Exit IP", st.wrap(ansiRed, msg))
		return
	}

	ipLine := ni.IP
	if ni.Country != "" {
		ipLine += " (" + ni.Country + ")"
	}
	if ni.Warp != "" {
		ipLine += " [WARP: " + ni.Warp + "]"
	}
	fmt.Fprintf(w, "  %-11s : %s\n", "Exit IP", st.wrap(ansiBold, ipLine))

	if ni.ASN != "" || ni.ISP != "" {
		asnISP := strings.TrimSpace(ni.ASN)
		if ni.ISP != "" {
			if asnISP != "" {
				asnISP += " · " + ni.ISP
			} else {
				asnISP = ni.ISP
			}
		}
		fmt.Fprintf(w, "  %-11s : %s\n", "ASN / ISP", asnISP)
	}

	if ni.Prefix != "" {
		fmt.Fprintf(w, "  %-11s : %s\n", "Prefix", st.wrap(ansiDim, ni.Prefix))
	}
}

func formatStatus(status checks.Status, region string) (string, string) {
	label := ""
	color := ansiReset
	switch status {
	case checks.StatusUnlocked:
		label = "Unlocked"
		color = ansiGreen
	case checks.StatusOriginals:
		label = "Originals"
		color = ansiYellow
	case checks.StatusUnavailable:
		label = "Unavailable"
		color = ansiRed
	case checks.StatusUnsupported:
		label = "Unsupported"
		color = ansiRed
	case checks.StatusBlocked:
		label = "Blocked"
		color = ansiMagenta
	case checks.StatusUnexpected:
		label = "Unexpected"
		color = ansiYellow
	case checks.StatusError:
		label = "Error"
		color = ansiRed
	default:
		label = string(status)
	}
	if region != "" {
		label += " (" + region + ")"
	}
	return label, color
}

func padRight(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(s))
}

// GroupList renders the --list table of available groups and checks.
func GroupList(w io.Writer, groups []checks.GroupInfo, useColor bool) {
	st := styler{color: useColor}
	fmt.Fprintf(w, "%s\n\n", st.wrap(ansiBold+ansiCyan, "Available check groups (default: "+checks.DefaultGroups+", or 'all'):"))
	for _, g := range groups {
		names := make([]string, 0, len(g.Checks))
		for _, c := range g.Checks {
			names = append(names, c.Name)
		}
		fmt.Fprintf(w, "  %-8s %-18s %s\n",
			st.wrap(ansiBold, g.ID),
			st.wrap(ansiCyan, g.Title),
			strings.Join(names, ", "),
		)
	}
}
