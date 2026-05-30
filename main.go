package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	dataDir          = "sla_data"
	definitionsFile  = "sla_definitions.json"
	recordsFile      = "sla_records.json"
)

var validPeriods = map[string]bool{
	"daily":     true,
	"weekly":    true,
	"monthly":   true,
	"quarterly": true,
}

type SLADefinition struct {
	Service string  `json:"service"`
	Metric  string  `json:"metric"`
	Target  float64 `json:"target"`
	Period  string  `json:"period"`
}

type SLARecord struct {
	Service     string  `json:"service"`
	Metric      string  `json:"metric"`
	Month       string  `json:"month"`
	Actual      float64 `json:"actual"`
	DowntimeMin int     `json:"downtime_min"`
}

func dataFilePath(filename string) string {
	return filepath.Join(dataDir, filename)
}

func ensureDataDir() error {
	return os.MkdirAll(dataDir, 0755)
}

func loadDefinitions() ([]SLADefinition, error) {
	path := dataFilePath(definitionsFile)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []SLADefinition{}, nil
		}
		return nil, err
	}
	var defs []SLADefinition
	if err := json.Unmarshal(data, &defs); err != nil {
		return nil, err
	}
	return defs, nil
}

func saveDefinitions(defs []SLADefinition) error {
	data, err := json.MarshalIndent(defs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(dataFilePath(definitionsFile), data, 0644)
}

func loadRecords() ([]SLARecord, error) {
	path := dataFilePath(recordsFile)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []SLARecord{}, nil
		}
		return nil, err
	}
	var recs []SLARecord
	if err := json.Unmarshal(data, &recs); err != nil {
		return nil, err
	}
	return recs, nil
}

func saveRecords(recs []SLARecord) error {
	data, err := json.MarshalIndent(recs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(dataFilePath(recordsFile), data, 0644)
}

func parseArgs(args []string) map[string]string {
	result := make(map[string]string)
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "--") {
			key := args[i][2:]
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				result[key] = args[i+1]
				i++
			} else {
				result[key] = ""
			}
		}
	}
	return result
}

func cmdAddSLA(args []string) {
	flags := parseArgs(args)
	service := flags["service"]
	metric := flags["metric"]
	period := strings.ToLower(flags["period"])

	if service == "" || metric == "" || period == "" {
		fmt.Fprintln(os.Stderr, "错误：--service, --metric, --period 为必填项")
		os.Exit(1)
	}

	if !validPeriods[period] {
		fmt.Fprintf(os.Stderr, "错误：无效的监控周期 '%s'，只支持：daily/weekly/monthly/quarterly\n", flags["period"])
		os.Exit(1)
	}

	targetStr := flags["target"]
	if targetStr == "" {
		fmt.Fprintln(os.Stderr, "错误：--target 为必填项")
		os.Exit(1)
	}

	var target float64
	if _, err := fmt.Sscanf(targetStr, "%f", &target); err != nil {
		fmt.Fprintf(os.Stderr, "错误：无效的目标值 '%s'\n", targetStr)
		os.Exit(1)
	}

	if target < 0 || target > 100 {
		fmt.Fprintln(os.Stderr, "错误：目标值必须在 [0, 100] 范围内")
		os.Exit(1)
	}

	if err := ensureDataDir(); err != nil {
		fmt.Fprintf(os.Stderr, "错误：无法创建数据目录：%v\n", err)
		os.Exit(1)
	}

	defs, err := loadDefinitions()
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：加载SLA定义失败：%v\n", err)
		os.Exit(1)
	}

	for _, d := range defs {
		if d.Service == service && d.Metric == metric {
			fmt.Fprintf(os.Stderr, "错误：服务 '%s' 的指标 '%s' 已存在\n", service, metric)
			os.Exit(1)
		}
	}

	def := SLADefinition{
		Service: service,
		Metric:  metric,
		Target:  target,
		Period:  period,
	}
	defs = append(defs, def)

	if err := saveDefinitions(defs); err != nil {
		fmt.Fprintf(os.Stderr, "错误：保存SLA定义失败：%v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✓ SLA指标已添加：服务=%s, 指标=%s, 目标=%.1f%%, 周期=%s\n", service, metric, target, period)
}

func cmdRecord(args []string) {
	flags := parseArgs(args)
	service := flags["service"]
	metric := flags["metric"]
	month := flags["month"]

	if service == "" || metric == "" || month == "" {
		fmt.Fprintln(os.Stderr, "错误：--service, --metric, --month 为必填项")
		os.Exit(1)
	}

	if !isValidMonth(month) {
		fmt.Fprintf(os.Stderr, "错误：无效的月份格式 '%s'，应为 YYYY-MM\n", month)
		os.Exit(1)
	}

	actualStr := flags["actual"]
	if actualStr == "" {
		fmt.Fprintln(os.Stderr, "错误：--actual 为必填项")
		os.Exit(1)
	}

	var actual float64
	if _, err := fmt.Sscanf(actualStr, "%f", &actual); err != nil {
		fmt.Fprintf(os.Stderr, "错误：无效的实际值 '%s'\n", actualStr)
		os.Exit(1)
	}

	if actual < 0 || actual > 100 {
		fmt.Fprintln(os.Stderr, "错误：实际值必须在 [0, 100] 范围内")
		os.Exit(1)
	}

	downtimeStr := flags["downtime-min"]
	var downtime int
	if downtimeStr != "" {
		if _, err := fmt.Sscanf(downtimeStr, "%d", &downtime); err != nil {
			fmt.Fprintf(os.Stderr, "错误：无效的宕机时间 '%s'\n", downtimeStr)
			os.Exit(1)
		}
	}

	if err := ensureDataDir(); err != nil {
		fmt.Fprintf(os.Stderr, "错误：无法创建数据目录：%v\n", err)
		os.Exit(1)
	}

	defs, err := loadDefinitions()
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：加载SLA定义失败：%v\n", err)
		os.Exit(1)
	}

	found := false
	var matchedDef SLADefinition
	for _, d := range defs {
		if d.Service == service && d.Metric == metric {
			found = true
			matchedDef = d
			break
		}
	}
	if !found {
		fmt.Fprintf(os.Stderr, "错误：服务 '%s' 的指标 '%s' 不存在，请先添加SLA定义\n", service, metric)
		os.Exit(1)
	}

	recs, err := loadRecords()
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：加载SLA记录失败：%v\n", err)
		os.Exit(1)
	}

	for i, r := range recs {
		if r.Service == service && r.Metric == metric && r.Month == month {
			recs[i].Actual = actual
			recs[i].DowntimeMin = downtime
			if err := saveRecords(recs); err != nil {
				fmt.Fprintf(os.Stderr, "错误：保存SLA记录失败：%v\n", err)
				os.Exit(1)
			}
			status := "达标"
			if actual < matchedDef.Target {
				status = "未达标"
			}
			fmt.Printf("✓ SLA记录已更新：服务=%s, 指标=%s, 月份=%s, 实际=%.1f%%, 宕机=%d分钟 [%s]\n",
				service, metric, month, actual, downtime, status)
			return
		}
	}

	rec := SLARecord{
		Service:     service,
		Metric:      metric,
		Month:       month,
		Actual:      actual,
		DowntimeMin: downtime,
	}
	recs = append(recs, rec)

	if err := saveRecords(recs); err != nil {
		fmt.Fprintf(os.Stderr, "错误：保存SLA记录失败：%v\n", err)
		os.Exit(1)
	}

	status := "达标"
	if actual < matchedDef.Target {
		status = "未达标"
	}
	fmt.Printf("✓ SLA记录已添加：服务=%s, 指标=%s, 月份=%s, 实际=%.1f%%, 宕机=%d分钟 [%s]\n",
		service, metric, month, actual, downtime, status)
}

func cmdReport(args []string) {
	flags := parseArgs(args)
	service := flags["service"]

	if service == "" {
		fmt.Fprintln(os.Stderr, "错误：--service 为必填项")
		os.Exit(1)
	}

	defs, err := loadDefinitions()
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：加载SLA定义失败：%v\n", err)
		os.Exit(1)
	}

	var serviceDefs []SLADefinition
	for _, d := range defs {
		if d.Service == service {
			serviceDefs = append(serviceDefs, d)
		}
	}

	if len(serviceDefs) == 0 {
		fmt.Fprintf(os.Stderr, "错误：服务 '%s' 不存在，请先使用 add-sla 添加SLA定义\n", service)
		os.Exit(1)
	}

	recs, err := loadRecords()
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：加载SLA记录失败：%v\n", err)
		os.Exit(1)
	}

	fmt.Printf("┌─────────────────────────────────────────────────────────────────────┐\n")
	fmt.Printf("│  SLA达成报告 - 服务：%-46s │\n", service)
	fmt.Printf("├──────────┬──────────┬──────────┬──────────┬──────────┬────────────┤\n")
	fmt.Printf("│ 指标     │ 周期     │ 目标(%%)  │ 月份     │ 实际(%%)  │ 状态       │\n")
	fmt.Printf("├──────────┼──────────┼──────────┼──────────┼──────────┼────────────┤\n")

	for _, def := range serviceDefs {
		var metricRecs []SLARecord
		for _, r := range recs {
			if r.Service == service && r.Metric == def.Metric {
				metricRecs = append(metricRecs, r)
			}
		}
		sort.Slice(metricRecs, func(i, j int) bool {
			return metricRecs[i].Month < metricRecs[j].Month
		})

		if len(metricRecs) == 0 {
			fmt.Printf("│ %-8s │ %-8s │ %8.1f │ %-8s │ %-8s │ %-10s │\n",
				truncate(def.Metric, 8), truncate(def.Period, 8), def.Target, "-", "-", "无记录")
		} else {
			for i, r := range metricRecs {
				status := "✓ 达标"
				if r.Actual < def.Target {
					status = "✗ 未达标"
				}
				metricDisplay := "-"
				if i == 0 {
					metricDisplay = truncate(def.Metric, 8)
				}
				periodDisplay := "-"
				if i == 0 {
					periodDisplay = truncate(def.Period, 8)
				}
				targetDisplay := "-"
				if i == 0 {
					targetDisplay = fmt.Sprintf("%8.1f", def.Target)
				}
				fmt.Printf("│ %-8s │ %-8s │ %8s │ %-8s │ %8.1f │ %-10s │\n",
					metricDisplay, periodDisplay, targetDisplay, r.Month, r.Actual, status)
			}
		}
		fmt.Printf("├──────────┼──────────┼──────────┼──────────┼──────────┼────────────┤\n")
	}

	totalRecords := 0
	breachCount := 0
	totalDowntime := 0
	for _, def := range serviceDefs {
		for _, r := range recs {
			if r.Service == service && r.Metric == def.Metric {
				totalRecords++
				totalDowntime += r.DowntimeMin
				if r.Actual < def.Target {
					breachCount++
				}
			}
		}
	}

	fmt.Printf("│ 统计：总记录=%d, 达标=%d, 未达标=%d, 总宕机=%d分钟%24s│\n",
		totalRecords, totalRecords-breachCount, breachCount, totalDowntime, "")
	fmt.Printf("└─────────────────────────────────────────────────────────────────────┘\n")
}

func cmdBreach() {
	defs, err := loadDefinitions()
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：加载SLA定义失败：%v\n", err)
		os.Exit(1)
	}

	recs, err := loadRecords()
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：加载SLA记录失败：%v\n", err)
		os.Exit(1)
	}

	type breachEntry struct {
		Service     string
		Metric      string
		Month       string
		Target      float64
		Actual      float64
		Diff        float64
		DowntimeMin int
	}

	var breaches []breachEntry
	for _, r := range recs {
		for _, d := range defs {
			if d.Service == r.Service && d.Metric == r.Metric && r.Actual < d.Target {
				breaches = append(breaches, breachEntry{
					Service:     r.Service,
					Metric:      r.Metric,
					Month:       r.Month,
					Target:      d.Target,
					Actual:      r.Actual,
					Diff:        d.Target - r.Actual,
					DowntimeMin: r.DowntimeMin,
				})
			}
		}
	}

	if len(breaches) == 0 {
		fmt.Println("✓ 所有SLA记录均达标，无违规记录")
		return
	}

	sort.Slice(breaches, func(i, j int) bool {
		if breaches[i].Service != breaches[j].Service {
			return breaches[i].Service < breaches[j].Service
		}
		if breaches[i].Month != breaches[j].Month {
			return breaches[i].Month < breaches[j].Month
		}
		return breaches[i].Diff > breaches[j].Diff
	})

	fmt.Printf("┌──────────┬──────────┬──────────┬──────────┬──────────┬──────────┬──────────┐\n")
	fmt.Printf("│ 服务     │ 指标     │ 月份     │ 目标(%%)  │ 实际(%%)  │ 差值(%%)  │ 宕机(分) │\n")
	fmt.Printf("├──────────┼──────────┼──────────┼──────────┼──────────┼──────────┼──────────┤\n")

	for _, b := range breaches {
		fmt.Printf("│ %-8s │ %-8s │ %-8s │ %8.1f │ %8.1f │ %8.1f │ %8d │\n",
			truncate(b.Service, 8), truncate(b.Metric, 8), b.Month,
			b.Target, b.Actual, b.Diff, b.DowntimeMin)
	}

	fmt.Printf("├──────────┼──────────┼──────────┼──────────┼──────────┼──────────┼──────────┤\n")
	fmt.Printf("│ 共 %d 条未达标记录%56s│\n", len(breaches), "")
	fmt.Printf("└──────────┴──────────┴──────────┴──────────┴──────────┴──────────┴──────────┘\n")
}

func truncate(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-1]) + "…"
}

func isValidMonth(s string) bool {
	if len(s) != 7 {
		return false
	}
	if s[4] != '-' {
		return false
	}
	var year, month int
	if _, err := fmt.Sscanf(s, "%d-%d", &year, &month); err != nil {
		return false
	}
	return year >= 2000 && year <= 9999 && month >= 1 && month <= 12
}

func printUsage() {
	fmt.Println("SLA管理工具 - 用法：")
	fmt.Println()
	fmt.Println("  go run main.go add-sla   --service <服务名> --metric <指标名> --target <目标值%> --period <daily|weekly|monthly|quarterly>")
	fmt.Println("  go run main.go record    --service <服务名> --metric <指标名> --month <YYYY-MM> --actual <实际值%> --downtime-min <宕机分钟数>")
	fmt.Println("  go run main.go report    --service <服务名>")
	fmt.Println("  go run main.go breach")
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]
	args := os.Args[2:]

	switch command {
	case "add-sla":
		cmdAddSLA(args)
	case "record":
		cmdRecord(args)
	case "report":
		cmdReport(args)
	case "breach":
		cmdBreach()
	default:
		fmt.Fprintf(os.Stderr, "错误：未知命令 '%s'\n\n", command)
		printUsage()
		os.Exit(1)
	}
}
