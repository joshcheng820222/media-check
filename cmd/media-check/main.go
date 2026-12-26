package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/joshcheng820222/media-check/internal/checks"
	"github.com/joshcheng820222/media-check/internal/httpclient"
	"github.com/joshcheng820222/media-check/internal/netinfo"
	"github.com/joshcheng820222/media-check/internal/render"
	"github.com/joshcheng820222/media-check/internal/version"
)

type cliConfig struct {
	ipv4Only bool
	ipv6Only bool
	region   string
	list     bool
	jsonOut  bool
	noColor  bool
	timeout  time.Duration
	showVer  bool
}

func parseFlags(args []string, stderr io.Writer) (cliConfig, error) {
	var cfg cliConfig
	fs := flag.NewFlagSet("media-check", flag.ContinueOnError)
	fs.SetOutput(stderr)

	fs.BoolVar(&cfg.ipv4Only, "4", false, "Check IPv4 only")
	fs.BoolVar(&cfg.ipv6Only, "6", false, "Check IPv6 only")
	fs.StringVar(&cfg.region, "r", checks.DefaultGroups, "Comma-separated check groups (e.g. global,ai,hk,tw,jp,sg,us or all)")
	fs.StringVar(&cfg.region, "region", checks.DefaultGroups, "Comma-separated check groups (alias for -r)")
	fs.BoolVar(&cfg.list, "list", false, "List available check groups and services")
	fs.BoolVar(&cfg.jsonOut, "json", false, "Output structured JSON")
	fs.BoolVar(&cfg.noColor, "no-color", false, "Disable ANSI color output")
	fs.DurationVar(&cfg.timeout, "timeout", 10*time.Second, "Per-request timeout (e.g. 8s, 15s)")
	fs.BoolVar(&cfg.showVer, "version", false, "Print version information")

	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: media-check [flags]\n\n")
		fmt.Fprintf(stderr, "Fast single-binary streaming & AI unlock checker.\n\nFlags:\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	if cfg.ipv4Only && cfg.ipv6Only {
		return cfg, fmt.Errorf("cannot specify both -4 and -6")
	}
	if cfg.timeout <= 0 {
		return cfg, fmt.Errorf("--timeout must be positive")
	}
	return cfg, nil
}

func shouldUseColor(noColorFlag bool, stdout *os.File) bool {
	if noColorFlag {
		return false
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	if stdout == nil {
		return false
	}
	fi, err := stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func run(args []string, stdout, stderr io.Writer, stdoutFile *os.File) int {
	cfg, err := parseFlags(args, stderr)
	if err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	if cfg.showVer {
		fmt.Fprintln(stdout, version.String())
		return 0
	}

	useColor := shouldUseColor(cfg.noColor, stdoutFile)

	if cfg.list {
		render.GroupList(stdout, checks.AllGroups(), useColor)
		return 0
	}

	groups, err := checks.ResolveGroups(cfg.region)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	start := time.Now()
	ctx := context.Background()

	var families []render.FamilyReport

	switch {
	case cfg.ipv4Only:
		families = append(families, runFamily(ctx, httpclient.FamilyIPv4, cfg.timeout, groups, false))
	case cfg.ipv6Only:
		families = append(families, runFamily(ctx, httpclient.FamilyIPv6, cfg.timeout, groups, false))
	default:
		// Default mode: run IPv4, and run IPv6 only if IPv6 exit connectivity is detected.
		families = append(families, runFamily(ctx, httpclient.FamilyIPv4, cfg.timeout, groups, false))
		families = append(families, runFamily(ctx, httpclient.FamilyIPv6, cfg.timeout, groups, true))
	}

	rep := render.Report{
		Version:   version.Version,
		Timestamp: time.Now(),
		ElapsedMS: time.Since(start).Milliseconds(),
		Families:  families,
	}

	if cfg.jsonOut {
		if err := render.JSON(stdout, rep); err != nil {
			fmt.Fprintf(stderr, "error writing json: %v\n", err)
			return 1
		}
		return 0
	}

	if err := render.Terminal(stdout, rep, useColor); err != nil {
		fmt.Fprintf(stderr, "error rendering output: %v\n", err)
		return 1
	}
	return 0
}

func runFamily(ctx context.Context, family httpclient.Family, timeout time.Duration, groups []checks.GroupInfo, optional bool) render.FamilyReport {
	client := httpclient.New(httpclient.Options{
		Family:  family,
		Timeout: timeout,
	})

	// Use a tighter probe timeout for optional IPv6 auto-detection so IPv4-only hosts stay fast.
	probeTimeout := timeout
	if optional && probeTimeout > 4*time.Second {
		probeTimeout = 4 * time.Second
	}
	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	ni := netinfo.Detect(probeCtx, client, nil)
	cancel()

	if !ni.Available {
		if optional {
			return render.FamilyReport{
				Family:  family,
				NetInfo: netinfo.Info{Family: family, Available: false},
				Skipped: true,
				Note:    "Not available (skipped)",
			}
		}
		return render.FamilyReport{
			Family:  family,
			NetInfo: ni,
		}
	}

	results := checks.RunGroups(ctx, client, groups, 8)
	return render.FamilyReport{
		Family:  family,
		NetInfo: ni,
		Groups:  results,
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Stdout))
}
