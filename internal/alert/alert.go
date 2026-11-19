// Package alert evaluates threshold rules such as "cpu>90" or "disk:/>=95"
// against a metrics.Snapshot.
//
// Rule syntax:  METRIC[:TARGET] OP NUMBER[%]
//
//	METRIC  cpu | mem | swap | disk | load1 | load5 | load15
//	TARGET  only for disk: a mount point (default: every disk)
//	OP      >  >=  <  <=
//
// Percent metrics (cpu, mem, swap, disk) compare usage percentages; load
// metrics compare the raw load average.
package alert

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Shubham-Patel07/go-sysmon/internal/metrics"
)

// Rule is one parsed threshold.
type Rule struct {
	Raw       string  // original text, for messages
	Metric    string  // cpu, mem, swap, disk, load1, load5, load15
	Target    string  // disk mount point, or "" for all
	Op        string  // >, >=, <, <=
	Threshold float64 // the number to compare against
}

// ruleRe matches the rule syntax. The named parts, in order:
// metric, optional ":target", operator, number, optional "%".
var ruleRe = regexp.MustCompile(`^(cpu|mem|swap|disk|load1|load5|load15)(?::(\S+?))?(>=|<=|>|<)(\d+(?:\.\d+)?)%?$`)

// Parse parses a rule such as "cpu>90", "mem >= 80%" or "disk:/home>95".
func Parse(s string) (Rule, error) {
	compact := strings.Join(strings.Fields(s), "") // allow "cpu > 90"
	m := ruleRe.FindStringSubmatch(compact)
	if m == nil {
		return Rule{}, fmt.Errorf("invalid alert %q (expected e.g. cpu>90, mem>=80, disk:/>95, load1>4)", s)
	}
	// m[0] is the whole match; m[1..4] are the capture groups.
	r := Rule{Raw: s, Metric: m[1], Target: m[2], Op: m[3]}
	r.Threshold, _ = strconv.ParseFloat(m[4], 64) // the regexp guarantees a valid number

	if r.Target != "" && r.Metric != "disk" {
		return Rule{}, fmt.Errorf("invalid alert %q: only disk accepts a :target", s)
	}
	return r, nil
}

// ParseAll parses several rules, stopping at the first invalid one.
func ParseAll(specs []string) ([]Rule, error) {
	rules := make([]Rule, 0, len(specs))
	for _, s := range specs {
		r, err := Parse(s)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, nil
}

// Sections reports which metrics must be collected to evaluate the rules.
func Sections(rules []Rule) metrics.Sections {
	var sec metrics.Sections
	for _, r := range rules {
		switch r.Metric {
		case "cpu", "load1", "load5", "load15":
			sec.CPU = true
		case "mem", "swap":
			sec.Memory = true
		case "disk":
			sec.Disk = true
		}
	}
	return sec
}

// Check returns one Alert for every rule (and, for disk, every matching
// mount) whose condition is true in the snapshot.
func Check(rules []Rule, s metrics.Snapshot) []metrics.Alert {
	var alerts []metrics.Alert
	for _, r := range rules {
		for _, m := range measure(r, s) {
			if r.breached(m.value) {
				alerts = append(alerts, r.alert(m.subject, m.value))
			}
		}
	}
	return alerts
}

// measurement is one value a rule applies to.
type measurement struct {
	subject string
	value   float64
}

// measure extracts the value(s) a rule talks about. A section that was not
// collected yields no measurements, so it can never trigger.
func measure(r Rule, s metrics.Snapshot) []measurement {
	switch r.Metric {
	case "cpu":
		if s.CPU != nil {
			return []measurement{{"cpu", s.CPU.UsagePercent}}
		}
	case "load1", "load5", "load15":
		if s.CPU != nil {
			load := map[string]float64{
				"load1":  s.CPU.LoadAverage.Load1,
				"load5":  s.CPU.LoadAverage.Load5,
				"load15": s.CPU.LoadAverage.Load15,
			}
			return []measurement{{r.Metric, load[r.Metric]}}
		}
	case "mem":
		if s.Memory != nil {
			return []measurement{{"memory", s.Memory.UsedPercent}}
		}
	case "swap":
		if s.Memory != nil {
			return []measurement{{"swap", s.Memory.SwapUsedPercent}}
		}
	case "disk":
		var out []measurement
		for _, d := range s.Disks {
			if r.Target == "" || r.Target == d.MountPoint {
				out = append(out, measurement{"disk " + d.MountPoint, d.UsedPercent})
			}
		}
		return out
	}
	return nil
}

func (r Rule) breached(v float64) bool {
	switch r.Op {
	case ">":
		return v > r.Threshold
	case ">=":
		return v >= r.Threshold
	case "<":
		return v < r.Threshold
	case "<=":
		return v <= r.Threshold
	}
	return false
}

func (r Rule) alert(subject string, value float64) metrics.Alert {
	unit := "%"
	if strings.HasPrefix(r.Metric, "load") {
		unit = ""
	}
	return metrics.Alert{
		Rule:    r.Raw,
		Subject: subject,
		Value:   value,
		Message: fmt.Sprintf("%s is %.1f%s (threshold %s %g%s)", subject, value, unit, r.Op, r.Threshold, unit),
	}
}
