package main

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"token-monitor-engine/internal/budget"
	"token-monitor-engine/internal/db"
	"token-monitor-engine/internal/export"
	"token-monitor-engine/internal/pricing"
)

const Version = "1.0.0"
const ProtocolVersion = 1
const defaultPriceURL = "https://raw.githubusercontent.com/community/token-monitor-prices/main/prices.json"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "record":
		cmdRecord()
	case "query":
		cmdQuery()
	case "prune":
		cmdPrune()
	case "price-update":
		cmdPriceUpdate()
	case "--version", "-v":
		fmt.Printf("token-monitor-engine v%s (protocol v%d)\n", Version, ProtocolVersion)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprint(os.Stderr, `Usage:
  token-monitor-engine record              Record token usage (reads JSON from stdin)
  token-monitor-engine query [flags]       Query usage statistics
  token-monitor-engine prune <days>        Delete records older than N days
  token-monitor-engine price-update [url]  Update price table from remote URL
  token-monitor-engine --version           Show version info
`)
}

// ─── Record ─────────────────────────────────────────────────────────

type RecordInput struct {
	ProtocolVersion    int                            `json:"protocol_version,omitempty"`
	SessionID          string                         `json:"session_id"`
	Model              string                         `json:"model"`
	InputTokens        int64                          `json:"input_tokens"`
	OutputTokens       int64                          `json:"output_tokens"`
	OutputTokensCached int64                          `json:"output_tokens_cached,omitempty"`
	ProjectDir         string                         `json:"project_dir,omitempty"`
	Timestamp          string                         `json:"timestamp"`
	Pricing            map[string]pricing.PriceEntry  `json:"pricing,omitempty"`
}

type RecordOutput struct {
	Status   string         `json:"status"`
	RecordID int64          `json:"record_id,omitempty"`
	Cost     float64        `json:"cost,omitempty"`
	Budget   *budget.Status `json:"budget,omitempty"`
	Error    string         `json:"error,omitempty"`
}

func cmdRecord() {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	if !scanner.Scan() {
		writeRecordError("stdin read failed: " + scanner.Err().Error())
		return
	}

	var input RecordInput
	if err := json.Unmarshal([]byte(scanner.Text()), &input); err != nil {
		writeRecordError("invalid JSON: " + err.Error())
		return
	}

	if input.SessionID == "" {
		writeRecordError("session_id is required")
		return
	}
	if input.Model == "" {
		input.Model = "unknown"
	}
	if input.InputTokens < 0 || input.OutputTokens < 0 {
		writeRecordError("token count must be non-negative")
		return
	}
	if input.OutputTokensCached > input.OutputTokens {
		writeRecordError("cached output tokens must not exceed total output tokens")
		return
	}
	if input.OutputTokensCached < 0 {
		input.OutputTokensCached = 0
	}

	database, err := db.Open()
	if err != nil {
		writeRecordError("failed to open database: " + err.Error())
		return
	}
	defer database.Close()

	matcher := pricing.NewMatcher()
	matcher.MergeRuntime(input.Pricing)
	cost := matcher.CalculateCost(input.Model, input.InputTokens, input.OutputTokens, input.OutputTokensCached)

	recordID, err := database.InsertUsage(db.UsageRecord{
		SessionID:          input.SessionID,
		ModelName:          input.Model,
		InputTokens:        input.InputTokens,
		OutputTokens:       input.OutputTokens,
		OutputTokensCached: input.OutputTokensCached,
		Cost:               cost,
		ProjectDir:         sqlNullString(input.ProjectDir),
		Timestamp:          input.Timestamp,
	})
	if err != nil {
		db.WriteErrorLog("数据库写入失败 —— " + err.Error())
		writeRecordError("failed to insert record: " + err.Error())
		return
	}

	budgetCalc := budget.NewCalculator(database)
	status, err := budgetCalc.GetStatus()
	if err != nil {
		writeRecordError("failed to query budget: " + err.Error())
		return
	}

	output := RecordOutput{
		Status:   "ok",
		RecordID: recordID,
		Cost:     cost,
		Budget:   status,
	}
	writeJSON(output)
}

func writeRecordError(msg string) {
	writeJSON(RecordOutput{Status: "error", Error: msg})
}

func writeJSON(v interface{}) {
	data, _ := json.Marshal(v)
	fmt.Println(string(data))
}

// ─── Query ──────────────────────────────────────────────────────────

func cmdQuery() {
	fs := flag.NewFlagSet("query", flag.ExitOnError)
	today := fs.Bool("today", false, "Today's usage")
	week := fs.Bool("week", false, "Last 7 days trend")
	month := fs.Bool("month", false, "This month summary")
	all := fs.Bool("all", false, "All-time total")
	budgetFlag := fs.Bool("budget", false, "Budget status")
	model := fs.String("model", "", "Filter by model name")
	exportFlag := fs.String("export", "", "Export to CSV (auto or filepath)")
	formatFlag := fs.String("format", "text", "Output format: text|json")

	fs.Parse(os.Args[2:])

	database, err := db.Open()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer database.Close()

	if *budgetFlag {
		outputBudget(database, *formatFlag)
		return
	}

	var records []db.UsageRecord
	var queryType string

	switch {
	case *today:
		records, err = database.QueryByDate(time.Now().Format("2006-01-02"))
		queryType = "today"
	case *week:
		records, err = database.QueryLastDays(7)
		queryType = "week"
	case *month:
		records, err = database.QueryByMonth(time.Now().Format("2006-01"))
		queryType = "month"
	case *all:
		records, err = database.QueryAll()
		queryType = "all"
	}
	if queryType == "" {
		records, err = database.QueryAll()
		queryType = "all"
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Query error: %v\n", err)
		os.Exit(1)
	}

	if *model != "" {
		records = filterByModel(records, *model)
	}

	if *exportFlag != "" {
		filename := *exportFlag
		if filename == "auto" {
			filename = fmt.Sprintf("token_usage_%s.csv", time.Now().Format("2006-01-02_150405"))
		}
		count, err := export.ToCSV(records, filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Export error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Exported %d records to %s\n", count, filename)
		return
	}

	switch *formatFlag {
	case "json":
		outputJSON(records, queryType)
	default:
		outputText(records, queryType)
	}
}

func filterByModel(records []db.UsageRecord, model string) []db.UsageRecord {
	var filtered []db.UsageRecord
	for _, r := range records {
		if r.ModelName == model {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func outputText(records []db.UsageRecord, queryType string) {
	if len(records) == 0 {
		fmt.Println("No records found.")
		return
	}

	if queryType == "week" {
		fmt.Println("Token Usage Last 7 Days")
		weeklyTotals := make(map[string]struct {
			tokens int64
			cost   float64
		})
		maxTokens := int64(0)
		for _, r := range records {
			day := r.Timestamp[:10]
			entry := weeklyTotals[day]
			entry.tokens += r.InputTokens + r.OutputTokens
			entry.cost += r.Cost
			weeklyTotals[day] = entry
			if entry.tokens > maxTokens {
				maxTokens = entry.tokens
			}
		}

		var days []string
		for d := range weeklyTotals {
			days = append(days, d)
		}
		sort.Strings(days)
		barWidth := 20
		for _, d := range days {
			entry := weeklyTotals[d]
			barLen := 0
			if maxTokens > 0 {
				barLen = int(entry.tokens * int64(barWidth) / maxTokens)
			}
			bar := strings.Repeat("█", barLen)
			fmt.Printf("%s %s %s\n", d, bar, formatNumber(entry.tokens))
		}
		return
	}

	if queryType == "today" {
		fmt.Printf("Today (%s)\n", time.Now().Format("2006-01-02"))
	} else if queryType == "month" {
		fmt.Printf("Month (%s)\n", time.Now().Format("2006-01"))
	}

	var totalInput, totalOutput int64
	var totalCost float64
	for _, r := range records {
		totalInput += r.InputTokens
		totalOutput += r.OutputTokens
		totalCost += r.Cost
	}
	fmt.Printf("Input Tokens: %s\n", formatNumber(totalInput))
	fmt.Printf("Output Tokens: %s\n", formatNumber(totalOutput))
	fmt.Printf("Cost: $%.6f\n", totalCost)
}

func outputJSON(records []db.UsageRecord, queryType string) {
	type recordJSON struct {
		Date              string  `json:"date,omitempty"`
		Model             string  `json:"model"`
		InputTokens       int64   `json:"input_tokens"`
		OutputTokens      int64   `json:"output_tokens"`
		OutputTokensCached int64  `json:"output_tokens_cached"`
		Cost              float64 `json:"cost"`
	}

	var items []recordJSON
	var totalCost float64
	for _, r := range records {
		items = append(items, recordJSON{
			Date:               r.Timestamp[:10],
			Model:              r.ModelName,
			InputTokens:        r.InputTokens,
			OutputTokens:       r.OutputTokens,
			OutputTokensCached: r.OutputTokensCached,
			Cost:               r.Cost,
		})
		totalCost += r.Cost
	}

	output := map[string]interface{}{
		"status":     "ok",
		"query":      queryType,
		"count":      len(records),
		"records":    items,
		"total_cost": totalCost,
	}
	data, _ := json.MarshalIndent(output, "", "  ")
	fmt.Println(string(data))
}

func outputBudget(database *db.Database, format string) {
	calc := budget.NewCalculator(database)
	status, err := calc.GetStatus()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Budget query error: %v\n", err)
		os.Exit(1)
	}

	if format == "json" {
		data, _ := json.MarshalIndent(map[string]interface{}{
			"status": "ok",
			"query":  "budget",
			"daily": map[string]interface{}{
				"cost":     status.DailyCost,
				"limit":    status.DailyLimit,
				"warning":  status.DailyWarning,
				"exceeded": status.DailyExceeded,
			},
			"monthly": map[string]interface{}{
				"cost":     status.MonthlyCost,
				"limit":    status.MonthlyLimit,
				"warning":  status.MonthlyWarning,
				"exceeded": status.MonthlyExceeded,
			},
		}, "", "  ")
		fmt.Println(string(data))
		return
	}

	dailyPct := 0.0
	if status.DailyLimit > 0 {
		dailyPct = status.DailyCost / status.DailyLimit * 100
	}
	monthlyPct := 0.0
	if status.MonthlyLimit > 0 {
		monthlyPct = status.MonthlyCost / status.MonthlyLimit * 100
	}

	dailyFlag := ""
	if status.DailyWarning {
		dailyFlag = " ⚠️"
	}
	if status.DailyExceeded {
		dailyFlag = " ❌"
	}
	monthlyFlag := ""
	if status.MonthlyWarning {
		monthlyFlag = " ⚠️"
	}
	if status.MonthlyExceeded {
		monthlyFlag = " ❌"
	}

	fmt.Printf("Daily: $%.2f / $%.2f (%.0f%%)%s\n", status.DailyCost, status.DailyLimit, dailyPct, dailyFlag)
	fmt.Printf("Monthly: $%.2f / $%.2f (%.0f%%)%s\n", status.MonthlyCost, status.MonthlyLimit, monthlyPct, monthlyFlag)
}

// ─── Prune ──────────────────────────────────────────────────────────

func cmdPrune() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "Usage: token-monitor-engine prune <days>")
		os.Exit(1)
	}

	days, err := strconv.Atoi(os.Args[2])
	if err != nil || days <= 0 {
		fmt.Fprintln(os.Stderr, "Error: days must be a positive integer")
		os.Exit(1)
	}

	database, err := db.Open()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer database.Close()

	count, err := database.DeleteOlderThan(days)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if count > 0 {
		fmt.Printf("Pruned %d records older than %d days.\n", count, days)
	} else {
		fmt.Printf("No records older than %d days found.\n", days)
	}
}

// ─── Price Update ───────────────────────────────────────────────────

type RemotePriceFile struct {
	Version   int                           `json:"version"`
	UpdatedAt string                        `json:"updated_at,omitempty"`
	Prices    map[string]pricing.PriceEntry `json:"prices"`
}

func cmdPriceUpdate() {
	url := defaultPriceURL
	if len(os.Args) >= 3 && os.Args[2] != "" {
		url = os.Args[2]
	}

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create request: %v\n", err)
		os.Exit(1)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to fetch remote prices: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "Remote returned status %d\n", resp.StatusCode)
		os.Exit(1)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to read response: %v\n", err)
		os.Exit(1)
	}

	var remote RemotePriceFile
	if err := json.Unmarshal(body, &remote); err != nil {
		fmt.Fprintf(os.Stderr, "Invalid JSON from remote: %v\n", err)
		os.Exit(1)
	}

	userPrices := loadUserPrices()
	matcher := pricing.NewMatcher()
	updatedCount := matcher.MergeRemote(remote.Prices, userPrices)
	mergedPrices := matcher.GetAllPrices()
	saveUserPrices(mergedPrices)

	preservedCount := 0
	for k := range userPrices {
		if _, ok := mergedPrices[k]; ok {
			preservedCount++
		}
	}

	plural := "s"
	if updatedCount == 1 {
		plural = ""
	}
	fmt.Printf("Updated %d price%s", updatedCount, plural)
	if preservedCount > 0 {
		userPlural := "s"
		if preservedCount == 1 {
			userPlural = ""
		}
		fmt.Printf(", %d user override%s preserved", preservedCount, userPlural)
	}
	fmt.Println(".")
}

func dataDir() string {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".config/opencode/plugins-data/token-monitor")
	os.MkdirAll(dir, 0700)
	return dir
}

func loadUserPrices() map[string]pricing.PriceEntry {
	path := filepath.Join(dataDir(), "pricing.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var file pricing.UserPriceFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil
	}
	return file.Prices
}

func saveUserPrices(prices map[string]pricing.PriceEntry) {
	path := filepath.Join(dataDir(), "pricing.json")
	file := pricing.UserPriceFile{
		Version:   1,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		Prices:    prices,
	}
	data, _ := json.MarshalIndent(file, "", "  ")
	os.WriteFile(path, data, 0600)
}

// ─── Helpers ────────────────────────────────────────────────────────

func sqlNullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{Valid: false}
	}
	return sql.NullString{String: s, Valid: true}
}

func formatNumber(n int64) string {
	in := strconv.FormatInt(n, 10)
	var out []byte
	for i, c := range in {
		if i > 0 && (len(in)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, byte(c))
	}
	return string(out)
}
