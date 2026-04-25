package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"clash-speedtest/internal/app"
	"clash-speedtest/internal/clash"
	"clash-speedtest/internal/config"
	"clash-speedtest/internal/detect"
	"clash-speedtest/internal/output"
	"clash-speedtest/internal/score"

	"golang.org/x/term"
)

var errCanceled = errors.New("canceled")

type options struct {
	configPath     string
	controller     string
	secret         string
	proxy          string
	include        string
	timeout        time.Duration
	json           bool
	nonInteractive bool
}

func Run(args []string, stdin io.Reader, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 0 {
		return runInteractive(context.Background(), stdin, stdout, stderr)
	}
	if args[0] == "--help" || args[0] == "-h" {
		printHelp(stdout)
		return 0
	}
	ctx := context.Background()
	switch args[0] {
	case "current":
		return runCurrent(ctx, args[1:], stdout, stderr)
	case "groups":
		return runGroups(ctx, args[1:], stdout, stderr)
	case "group":
		return runGroup(ctx, args[1:], stdin, stdout, stderr)
	case "targets":
		return runTargets(args[1:], stdout, stderr)
	case "config":
		return runConfig(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		printHelp(stderr)
		return 2
	}
}

func runInteractive(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) int {
	input := bufio.NewReader(stdin)
	fmt.Fprintln(stdout, "Detecting Clash Verge...")
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	controller, err := detect.Controller(ctx, controllerCandidates(cfg.Clash.Controller))
	if err != nil {
		fmt.Fprintln(stderr, "could not detect Controller:", err)
		fmt.Fprintln(stderr, "try: clash-speedtest groups --controller unix:///tmp/verge/verge-mihomo.sock")
		return 1
	}
	cfg.Clash.Controller = controller
	fmt.Fprintf(stdout, "  ok  Controller: %s\n", controller)

	proxy, err := detect.Proxy(ctx, proxyCandidates(cfg.Clash.Proxy), "https://api.github.com/rate_limit")
	if err != nil {
		fmt.Fprintln(stderr, "could not detect proxy:", err)
		fmt.Fprintln(stderr, "try: clash-speedtest current --proxy http://127.0.0.1:7897")
		return 1
	}
	cfg.Clash.Proxy = proxy
	fmt.Fprintf(stdout, "  ok  Proxy:      %s\n\n", proxy)

	client := app.NewClashClient(cfg)
	groups, err := app.Groups(ctx, client)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	writeCurrentSelections(stdout, groups)
	groupName, err := selectGroup(input, stdout, groups)
	if err != nil {
		if errors.Is(err, errCanceled) {
			fmt.Fprintln(stdout, "Canceled.")
			return 0
		}
		fmt.Fprintln(stderr, err)
		return 2
	}
	group, err := client.Group(ctx, groupName)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	options, filter, ok, err := reviewNodes(input, stdout, group.Name, group.Options, 10)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if !ok {
		fmt.Fprintln(stdout, "Canceled.")
		return 0
	}
	ok, err = confirm(input, stdout, testConfirmationPrompt(group.Name, len(options), filter))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if !ok {
		fmt.Fprintln(stdout, "Canceled.")
		return 0
	}

	progress := func(current, total int, node string) {
		fmt.Fprintf(stdout, "[%d/%d] Testing %s\n", current, total, node)
	}
	results, warnings, err := app.GroupWithOptions(ctx, cfg, client, func(string) app.Measurer {
		return app.DefaultMeasurer(cfg.Clash.Proxy)
	}, groupName, options, 800*time.Millisecond, progress)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, warning := range warnings {
		fmt.Fprintln(stderr, "warning:", warning)
	}
	if len(results) > 0 {
		fmt.Fprintf(stdout, "\nRecommended node: %s\n\n", results[0].NodeName)
	}
	if code := writeResults(stdout, stderr, results, false); code != 0 {
		return code
	}
	writePostResultsNote(stdout)
	return 0
}

func controllerCandidates(configured string) []string {
	candidates := []string{}
	if configured != "" {
		candidates = append(candidates, configured)
	}
	return append(candidates, "unix:///tmp/verge/verge-mihomo.sock", "http://127.0.0.1:9090")
}

func proxyCandidates(configured string) []string {
	candidates := []string{}
	if configured != "" {
		candidates = append(candidates, configured)
	}
	return append(candidates, "http://127.0.0.1:7897", "http://127.0.0.1:7890", "http://127.0.0.1:7891")
}

func runCurrent(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	opts, rest, err := parseFlags("current", args, stderr)
	if err != nil {
		return 2
	}
	if len(rest) != 0 {
		fmt.Fprintln(stderr, "usage: clash-speedtest current [options]")
		return 2
	}
	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	results, err := app.Current(ctx, cfg, app.DefaultMeasurer(cfg.Clash.Proxy))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return writeResults(stdout, stderr, results, opts.json)
}

func runGroups(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	opts, rest, err := parseFlags("groups", args, stderr)
	if err != nil {
		return 2
	}
	if len(rest) != 0 {
		fmt.Fprintln(stderr, "usage: clash-speedtest groups [options]")
		return 2
	}
	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	groups, err := app.Groups(ctx, app.NewClashClient(cfg))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for i, group := range groups {
		fmt.Fprintf(stdout, "%d\t%s\t%d nodes\tcurrent: %s\n", i+1, group.Name, len(group.Options), group.Now)
	}
	return 0
}

func runGroup(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	args = reorderGroupArgs(args)
	opts, rest, err := parseFlags("group", args, stderr)
	if err != nil {
		return 2
	}
	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	client := app.NewClashClient(cfg)
	groupName := ""
	if len(rest) > 0 {
		groupName = strings.Join(rest, " ")
	} else {
		groups, err := app.Groups(ctx, client)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if opts.nonInteractive || !isTerminal(stdin) {
			fmt.Fprintln(stderr, "group name required in non-interactive mode; run clash-speedtest groups")
			return 2
		}
		groupName, err = selectGroup(stdin, stdout, groups)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	group, err := client.Group(ctx, groupName)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	options := app.FilterOptions(group.Options, opts.include)
	if len(options) == 0 {
		fmt.Fprintf(stderr, "no nodes in %s match %q\n", groupName, opts.include)
		return 1
	}
	progressWriter := stdout
	if opts.json {
		progressWriter = stderr
	}
	results, warnings, err := app.GroupWithOptions(ctx, cfg, client, func(string) app.Measurer {
		return app.DefaultMeasurer(cfg.Clash.Proxy)
	}, groupName, options, 800*time.Millisecond, func(current, total int, node string) {
		fmt.Fprintf(progressWriter, "[%d/%d] Testing %s\n", current, total, node)
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, warning := range warnings {
		fmt.Fprintln(stderr, "warning:", warning)
	}
	return writeResults(stdout, stderr, results, opts.json)
}

func reorderGroupArgs(args []string) []string {
	valueFlags := map[string]bool{
		"--config":     true,
		"--controller": true,
		"--secret":     true,
		"--proxy":      true,
		"--include":    true,
		"--timeout":    true,
	}
	boolFlags := map[string]bool{
		"--json":            true,
		"--non-interactive": true,
	}
	var flags []string
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--") {
			name := arg
			if eq := strings.Index(arg, "="); eq >= 0 {
				name = arg[:eq]
			}
			switch {
			case valueFlags[name]:
				flags = append(flags, arg)
				if !strings.Contains(arg, "=") && i+1 < len(args) {
					flags = append(flags, args[i+1])
					i++
				}
			case boolFlags[name]:
				flags = append(flags, arg)
			default:
				positional = append(positional, arg)
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}

func runTargets(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "list" {
		fmt.Fprintln(stderr, "usage: clash-speedtest targets list")
		return 2
	}
	for _, target := range config.Default().Targets {
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", target.Name, target.Kind, target.URL)
	}
	return 0
}

func runConfig(args []string, stdout, stderr io.Writer) int {
	opts, rest, err := parseFlags("config", args, stderr)
	if err != nil {
		return 2
	}
	if len(rest) != 1 {
		fmt.Fprintln(stderr, "usage: clash-speedtest config <path|init> [--config path]")
		return 2
	}
	path := opts.configPath
	if path == "" {
		path = config.DefaultPath()
	}
	switch rest[0] {
	case "path":
		fmt.Fprintln(stdout, path)
		return 0
	case "init":
		if err := config.WriteDefault(path); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, path)
		return 0
	default:
		fmt.Fprintln(stderr, "usage: clash-speedtest config <path|init> [--config path]")
		return 2
	}
}

func parseFlags(name string, args []string, stderr io.Writer) (options, []string, error) {
	var opts options
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.configPath, "config", "", "config file path")
	fs.StringVar(&opts.controller, "controller", "", "Clash controller URL")
	fs.StringVar(&opts.secret, "secret", "", "Clash controller secret")
	fs.StringVar(&opts.proxy, "proxy", "", "local proxy URL")
	fs.StringVar(&opts.include, "include", "", "only test nodes containing keyword")
	fs.DurationVar(&opts.timeout, "timeout", 0, "command timeout")
	fs.BoolVar(&opts.json, "json", false, "write JSON output")
	fs.BoolVar(&opts.nonInteractive, "non-interactive", false, "disable prompts")
	if err := fs.Parse(args); err != nil {
		return options{}, nil, err
	}
	return opts, fs.Args(), nil
}

func loadConfig(opts options) (config.Config, error) {
	cfg, err := config.Load(opts.configPath)
	if err != nil {
		return config.Config{}, err
	}
	if opts.controller != "" {
		cfg.Clash.Controller = opts.controller
	}
	if opts.secret != "" {
		cfg.Clash.Secret = opts.secret
	}
	if opts.proxy != "" {
		cfg.Clash.Proxy = opts.proxy
	}
	return cfg, cfg.Validate()
}

func writeResults(stdout, stderr io.Writer, results []score.NodeResult, jsonOut bool) int {
	var err error
	if jsonOut {
		err = output.WriteJSON(stdout, results)
	} else {
		err = output.WriteTable(stdout, results)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func writeCurrentSelections(stdout io.Writer, groups []clash.Group) {
	if len(groups) == 0 {
		return
	}
	byName := map[string]clash.Group{}
	for _, group := range groups {
		byName[group.Name] = group
	}
	fmt.Fprintln(stdout, "Current proxy group usage:")
	fmt.Fprintln(stdout, "  Actual traffic depends on Clash rules. For OpenAI/ChatGPT, check the ChatGPT-related group.")
	fmt.Fprintln(stdout)
	for _, group := range groups {
		if strings.TrimSpace(group.Now) == "" {
			continue
		}
		effective := resolveEffectiveNode(group.Now, byName)
		if effective != group.Now {
			fmt.Fprintf(stdout, "  %s uses: %s -> %s\n", group.Name, group.Now, effective)
		} else {
			fmt.Fprintf(stdout, "  %s uses: %s\n", group.Name, group.Now)
		}
	}
	fmt.Fprintln(stdout)
}

func writePostResultsNote(stdout io.Writer) {
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "This tool only helps verify node quality. It leaves your Clash Verge selection unchanged after testing.")
}

func resolveEffectiveNode(name string, groups map[string]clash.Group) string {
	seen := map[string]bool{}
	current := name
	for {
		group, ok := groups[current]
		if !ok || group.Now == "" || seen[current] {
			return current
		}
		seen[current] = true
		current = group.Now
	}
}

func reviewNodes(stdin io.Reader, stdout io.Writer, groupName string, options []string, pageSize int) ([]string, string, bool, error) {
	if pageSize <= 0 {
		pageSize = 10
	}
	filtered := append([]string{}, options...)
	filter := ""
	page := 0
	reader := bufio.NewReader(stdin)
	for {
		writeNodePage(stdout, groupName, options, filtered, filter, page, pageSize)
		writeNodeCommands(stdout, len(filtered), filter)
		line, err := reader.ReadString('\n')
		if err != nil && strings.TrimSpace(line) == "" {
			return nil, "", false, err
		}
		cmd := strings.TrimSpace(line)
		switch {
		case cmd == "":
			return append([]string{}, filtered...), filter, true, nil
		case cmd == "q":
			return nil, "", false, nil
		case cmd == "n":
			if (page+1)*pageSize < len(filtered) {
				page++
			}
		case cmd == "p":
			if page > 0 {
				page--
			}
		case cmd == "c", cmd == "clear", cmd == "all":
			filter = ""
			filtered = append([]string{}, options...)
			page = 0
		case strings.HasPrefix(cmd, "/"):
			keyword := strings.TrimSpace(strings.TrimPrefix(cmd, "/"))
			next := app.FilterOptions(options, keyword)
			if len(next) == 0 {
				fmt.Fprintf(stdout, "No nodes match %q; keeping current list.\n\n", keyword)
				continue
			}
			filter = keyword
			filtered = next
			page = 0
		default:
			fmt.Fprintln(stdout, "Unknown command.")
		}
	}
}

func writeNodePage(stdout io.Writer, groupName string, all []string, filtered []string, filter string, page int, pageSize int) {
	totalPages := (len(filtered) + pageSize - 1) / pageSize
	if totalPages == 0 {
		totalPages = 1
	}
	if page >= totalPages {
		page = totalPages - 1
	}
	fmt.Fprintln(stdout, "\nStep 2/3: Choose nodes to test")
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "Group: %s\n", groupName)
	fmt.Fprintf(stdout, "Nodes: %d total, %d selected\n", len(all), len(filtered))
	if filter == "" {
		fmt.Fprintln(stdout, "Filter: none")
	} else {
		fmt.Fprintf(stdout, "Filter: %s\n", filterLabel(filter))
	}
	fmt.Fprintf(stdout, "Page %d/%d\n\n", page+1, totalPages)
	start := page * pageSize
	end := start + pageSize
	if end > len(filtered) {
		end = len(filtered)
	}
	for i := start; i < end; i++ {
		fmt.Fprintf(stdout, "  %d. %s\n", i+1, filtered[i])
	}
	fmt.Fprintln(stdout)
}

func writeNodeCommands(stdout io.Writer, count int, filter string) {
	fmt.Fprintln(stdout, "Commands:")
	fmt.Fprintln(stdout, "  Enter       Start testing selected nodes")
	fmt.Fprintln(stdout, "  /keywords   Filter, e.g. /新加坡 美国 日本")
	fmt.Fprintln(stdout, "  all         Select all nodes")
	fmt.Fprintln(stdout, "  clear       Clear filter")
	fmt.Fprintln(stdout, "  n           Next page")
	fmt.Fprintln(stdout, "  p           Previous page")
	fmt.Fprintln(stdout, "  q           Cancel")
	fmt.Fprint(stdout, "\nYour choice: ")
}

func filterLabel(filter string) string {
	keywords := app.ParseKeywords(filter)
	if len(keywords) == 0 {
		return "none"
	}
	return strings.Join(keywords, " OR ")
}

func testConfirmationPrompt(groupName string, selectedCount int, filter string) string {
	var b strings.Builder
	fmt.Fprintln(&b, "Step 3/3: Start test")
	fmt.Fprintln(&b)
	fmt.Fprintf(&b, "Group: %s\n", groupName)
	fmt.Fprintf(&b, "Selected nodes: %d\n", selectedCount)
	if strings.TrimSpace(filter) == "" {
		fmt.Fprintln(&b, "Filter: none")
	} else {
		fmt.Fprintf(&b, "Filter: %s\n", filterLabel(filter))
	}
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "Testing probes selected nodes one by one through Clash.")
	fmt.Fprintln(&b, "Original group selection is restored after testing.")
	fmt.Fprintln(&b)
	fmt.Fprint(&b, "Start test?")
	return b.String()
}

func selectGroup(stdin io.Reader, stdout io.Writer, groups []clash.Group) (string, error) {
	if len(groups) == 0 {
		return "", fmt.Errorf("no selectable proxy groups found")
	}
	fmt.Fprintln(stdout, "Available proxy groups:")
	fmt.Fprintln(stdout)
	for i, group := range groups {
		fmt.Fprintf(stdout, "  %d. %s\t%d nodes, current: %s\n", i+1, group.Name, len(group.Options), group.Now)
	}
	fmt.Fprintf(stdout, "\nSelect group [1-%d], or q to cancel: ", len(groups))
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		return "", err
	}
	input := strings.TrimSpace(line)
	if strings.EqualFold(input, "q") {
		return "", errCanceled
	}
	choice, err := strconv.Atoi(input)
	if err != nil || choice < 1 || choice > len(groups) {
		return "", fmt.Errorf("invalid group selection")
	}
	return groups[choice-1].Name, nil
}

func confirm(stdin io.Reader, stdout io.Writer, prompt string) (bool, error) {
	fmt.Fprintf(stdout, "%s [Y/n] ", prompt)
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		return false, err
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "" || answer == "y" || answer == "yes", nil
}

func isTerminal(r io.Reader) bool {
	if f, ok := r.(*os.File); ok {
		return term.IsTerminal(int(f.Fd()))
	}
	return false
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: clash-speedtest <command> [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  current       Measure the currently selected node")
	fmt.Fprintln(w, "  group         Measure nodes in a Clash proxy group")
	fmt.Fprintln(w, "  groups        List selectable Clash proxy groups")
	fmt.Fprintln(w, "  targets list  List built-in measurement targets")
	fmt.Fprintln(w, "  config path   Print the active config path")
	fmt.Fprintln(w, "  config init   Create the default TOML config")
}
