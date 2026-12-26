package checks

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

// DefaultGroups is the default -r / --region selection.
const DefaultGroups = "global,ai"

// AllGroups returns every registered group in display order.
func AllGroups() []GroupInfo {
	return []GroupInfo{
		{
			ID:          "global",
			Title:       "Global Streaming",
			Description: "Netflix, Disney+, YouTube Premium, Prime Video, TikTok, DAZN, Spotify",
			Checks: []Check{
				NetflixCheck(),
				DisneyCheck(),
				YouTubeCheck(),
				PrimeVideoCheck(),
				TikTokCheck(),
				DAZNCheck(),
				SpotifyCheck(),
			},
		},
		{
			ID:          "ai",
			Title:       "AI Services",
			Description: "OpenAI ChatGPT, Anthropic Claude, Google Gemini, Microsoft Copilot, Perplexity AI, xAI Grok",
			Checks: []Check{
				OpenAICheck(),
				ClaudeCheck(),
				GeminiCheck(),
				CopilotCheck(),
				PerplexityCheck(),
				GrokCheck(),
			},
		},
		{
			ID:          "hk",
			Title:       "Hong Kong",
			Description: "Bilibili HK/MO/TW, myTV SUPER",
			Checks: []Check{
				BilibiliHKCheck(),
				MyTVSuperCheck(),
			},
		},
		{
			ID:          "tw",
			Title:       "Taiwan",
			Description: "Bilibili TW",
			Checks: []Check{
				BilibiliTWCheck(),
			},
		},
		{
			ID:          "jp",
			Title:       "Japan",
			Description: "Abema TV",
			Checks: []Check{
				AbemaCheck(),
			},
		},
		{
			ID:          "sg",
			Title:       "Singapore",
			Description: "meWATCH",
			Checks: []Check{
				MeWatchCheck(),
			},
		},
		{
			ID:          "us",
			Title:       "United States",
			Description: "Hulu",
			Checks: []Check{
				HuluCheck(),
			},
		},
	}
}

// ResolveGroups parses a comma-separated group selector (e.g. "global,ai" or "all")
// and returns the matching groups in canonical order.
func ResolveGroups(spec string) ([]GroupInfo, error) {
	all := AllGroups()
	byID := make(map[string]GroupInfo, len(all))
	for _, g := range all {
		byID[g.ID] = g
	}

	spec = strings.TrimSpace(strings.ToLower(spec))
	if spec == "" {
		spec = DefaultGroups
	}

	if spec == "all" {
		return all, nil
	}

	seen := make(map[string]bool)
	var selected []GroupInfo
	for _, raw := range strings.Split(spec, ",") {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if id == "all" {
			return all, nil
		}
		g, ok := byID[id]
		if !ok {
			valid := make([]string, 0, len(all)+1)
			for _, ag := range all {
				valid = append(valid, ag.ID)
			}
			valid = append(valid, "all")
			return nil, fmt.Errorf("unknown region/group %q (available: %s)", id, strings.Join(valid, ", "))
		}
		if !seen[id] {
			seen[id] = true
			selected = append(selected, g)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("no check groups selected")
	}
	return selected, nil
}

// GroupResult holds all check results for one group.
type GroupResult struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Results []Result `json:"results"`
}

// RunGroups executes all checks across the selected groups concurrently (bounded concurrency)
// while preserving deterministic group and check order in the returned slice.
func RunGroups(ctx context.Context, client *httpclient.Client, groups []GroupInfo, maxConcurrency int) []GroupResult {
	if maxConcurrency <= 0 {
		maxConcurrency = 8
	}

	out := make([]GroupResult, len(groups))
	for gi, g := range groups {
		out[gi] = GroupResult{
			ID:      g.ID,
			Title:   g.Title,
			Results: make([]Result, len(g.Checks)),
		}
	}

	sem := make(chan struct{}, maxConcurrency)
	var wg sync.WaitGroup

	for gi, g := range groups {
		for ci, chk := range g.Checks {
			wg.Add(1)
			go func(gi, ci int, chk Check) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				perCheckCtx, cancel := context.WithTimeout(ctx, client.Timeout())
				defer cancel()

				start := time.Now()
				res := chk.Run(perCheckCtx, client)
				if res.ID == "" {
					res.ID = chk.ID
				}
				if res.Name == "" {
					res.Name = chk.Name
				}
				if res.Group == "" {
					res.Group = chk.Group
				}
				out[gi].Results[ci] = withLatency(res, start)
			}(gi, ci, chk)
		}
	}

	wg.Wait()
	return out
}
