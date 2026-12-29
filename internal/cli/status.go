// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"latere.ai/x/pkg/otel"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/edge"
	"latere.ai/x/wallfacer/internal/pkg/ansi"
	"latere.ai/x/wallfacer/internal/pkg/headline"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// taskUsage mirrors the JSON shape of store.TaskUsage (cost field only).
type taskUsage struct {
	CostUSD float64 `json:"cost_usd"`
}

// taskSummary mirrors a minimal subset of the store.Task JSON representation.
type taskSummary struct {
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	Prompt string    `json:"prompt"`
	Status string    `json:"status"`
	Turns  int       `json:"turns"`
	Usage  taskUsage `json:"usage"`
	Parts  struct {
		Going int       `json:"going"`
		Usage taskUsage `json:"usage"`
	} `json:"parts"`
}

// heading is the status below which a task stands. One is at work while others do parts of it.
func (t taskSummary) heading() string {
	if t.Status == "waiting" && t.Parts.Going > 0 {
		return "in_progress"
	}
	return t.Status
}

func (t taskSummary) cost() float64 { return t.Usage.CostUSD + t.Parts.Usage.CostUSD }

// statusColors maps a status to its colour on the board.
var statusColors = map[string]string{
	"backlog":     ansi.White,
	"in_progress": ansi.Blue,
	"waiting":     ansi.Yellow,
	"committing":  ansi.Cyan,
	"done":        ansi.Green,
	"failed":      ansi.Red,
	"cancelled":   ansi.Gray,
}

// statusOrder controls the top-to-bottom display order of sections.
var statusOrder = []string{
	"in_progress",
	"waiting",
	"committing",
	"backlog",
	"failed",
	"done",
	"cancelled",
}

// statusLabel returns a human-readable heading for a status value.
func statusLabel(s string) string {
	labels := map[string]string{
		"backlog":     "Backlog",
		"in_progress": "In Progress",
		"waiting":     "Waiting",
		"committing":  "Committing",
		"done":        "Done",
		"failed":      "Failed",
		"cancelled":   "Cancelled",
	}
	if l, ok := labels[s]; ok {
		return l
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// groupByStatus groups tasks by the status below which they stand.
func groupByStatus(tasks []taskSummary) map[string][]taskSummary {
	groups := make(map[string][]taskSummary)
	for _, t := range tasks {
		groups[t.heading()] = append(groups[t.heading()], t)
	}
	return groups
}

// formatCost formats a USD cost as a dollar string with 4 decimal places.
func formatCost(usd float64) string {
	return fmt.Sprintf("$%.4f", usd)
}

// boardClient asks a server for the board of one of its workspaces.
type boardClient struct {
	addr string
	key  string // the server key; a local instance always has one
	// workspace is the name or the id of the workspace; empty for the one that was
	// opened last.
	workspace string
}

// get returns the body of a successful answer. The error names the server and
// what went wrong.
func (c boardClient) get(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.addr+path, nil)
	if err != nil {
		return nil, fmt.Errorf("server address %s: %w", c.addr, err)
	}
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := otel.HTTPClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("server not reachable at %s: %w", c.addr, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the server at %s answered %s", c.addr, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read the answer of %s: %w", c.addr, err)
	}
	return body, nil
}

func (c boardClient) decode(ctx context.Context, path string, into any) error {
	body, err := c.get(ctx, path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, into, jsonopt.Read); err != nil {
		return fmt.Errorf("read the answer of %s: %w", c.addr, err)
	}
	return nil
}

// workspaceSummary is the part of a workspace that the command needs.
type workspaceSummary struct {
	ID      string   `json:"id"`
	Org     string   `json:"org"`
	Name    string   `json:"name"`
	Folders []string `json:"folders"`
}

// label is the name of the workspace, or else its folders.
func (ws workspaceSummary) label() string {
	return cmp.Or(ws.Name, strings.Join(ws.Folders, ", "), ws.ID)
}

// tasksPath is the address of the tasks that are not archived.
func (ws workspaceSummary) tasksPath() string {
	return "/api/o/" + url.PathEscape(ws.Org) + "/w/" + url.PathEscape(ws.ID) + "/tasks?include_archived=false"
}

// find returns the workspace that c names.
func (c boardClient) find(ctx context.Context) (workspaceSummary, error) {
	var list struct {
		Workspaces []workspaceSummary `json:"workspaces"` // the one opened last first
	}
	if err := c.decode(ctx, "/api/workspaces", &list); err != nil {
		return workspaceSummary{}, err
	}
	for _, ws := range list.Workspaces {
		if c.workspace == "" || c.workspace == ws.ID || c.workspace == ws.Name {
			return ws, nil
		}
	}
	if c.workspace == "" {
		return workspaceSummary{}, fmt.Errorf("the server at %s has no workspace", c.addr)
	}
	return workspaceSummary{}, fmt.Errorf("the server at %s has no workspace %q", c.addr, c.workspace)
}

// board returns the workspace that c names and its tasks.
func (c boardClient) board(ctx context.Context) (workspaceSummary, []taskSummary, error) {
	ws, err := c.find(ctx)
	if err != nil {
		return ws, nil, err
	}
	var tasks []taskSummary
	err = c.decode(ctx, ws.tasksPath(), &tasks)
	return ws, tasks, err
}

// rawTasks returns the tasks of the workspace that c names as the server sent
// them.
func (c boardClient) rawTasks(ctx context.Context) ([]byte, error) {
	ws, err := c.find(ctx)
	if err != nil {
		return nil, err
	}
	return c.get(ctx, ws.tasksPath())
}

// printBoard renders the formatted board to stdout.
func printBoard(addr, workspace string, tasks []taskSummary) {
	colour := ansi.ColourFor(os.Stdout)
	fmt.Printf("%s  %s  %s   %s\n\n",
		colour.Paint(ansi.Bold, "Wallfacer"),
		addr,
		workspace,
		time.Now().Format("2006-01-02 15:04:05"),
	)

	groups := groupByStatus(tasks)

	for _, status := range statusOrder {
		group, ok := groups[status]
		if !ok || len(group) == 0 {
			continue
		}
		fmt.Printf("%s (%d)\n", colour.Paint(ansi.Bold+statusColors[status], statusLabel(status)), len(group))

		for _, t := range group {
			display := sanitize.Truncate(headline.Name(t.Title, t.Prompt), 55)

			idShort := t.ID
			if len(idShort) > 8 {
				idShort = idShort[:8] // utf8-safe: UUID text is ASCII
			}

			fmt.Printf("  %s  %-56s  turns=%-3d  %s\n",
				idShort,
				display,
				t.Turns,
				formatCost(t.cost()),
			)
		}
		fmt.Println()
	}

	var totalCost float64
	for _, t := range tasks {
		totalCost += t.cost()
	}
	fmt.Printf("Total: %d tasks   Aggregate cost: %s\n", len(tasks), formatCost(totalCost))
}

// RunStatus implements the `wallfacer status` subcommand.
func RunStatus(configDir string, args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	defaultAddr := cmp.Or(os.Getenv("ADDR"), "http://localhost:8080")
	addr := fs.String("addr", defaultAddr, "wallfacer server address (or ADDR env var)")
	watch := fs.Bool("watch", false, "re-render every 2 seconds until Ctrl-C")
	jsonOut := fs.Bool("json", false, "print the tasks as the JSON that the server sends, for scripting")
	workspace := fs.String("workspace", "", "name or id of the workspace (default: the one opened last)")
	home := homeFlag(fs)
	_ = fs.Parse(args)

	serverAddr := strings.TrimRight(*addr, "/")
	client := boardClient{addr: serverAddr, key: edge.ReadServerAPIKey(placeOf(configDir, *home, "", "").Config), workspace: *workspace}
	// The command's own root: Ctrl-C ends the process, so nothing cancels it.
	ctx := context.Background()

	if *jsonOut {
		body, err := client.rawTasks(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "wallfacer: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(string(body))
		return
	}

	render := func() bool {
		ws, tasks, err := client.board(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "wallfacer: %v\n", err)
			return false
		}
		printBoard(serverAddr, ws.label(), tasks)
		return true
	}

	if !*watch {
		if !render() {
			os.Exit(1)
		}
		return
	}

	for {
		if ansi.Terminal(os.Stdout) {
			fmt.Print(ansi.ClearScreen)
		}
		render()
		time.Sleep(2 * time.Second)
	}
}
