package scom

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Time windows and periods for performance queries: the plugin's native
// support for before/after comparisons (a server move, a CPU added).
//
//   - TimeFrom/TimeTo narrow one query to part of the dashboard's time range,
//     so a panel can show server A until a cutover and server B after it,
//     each query reading only its own slice.
//   - SplitAt cuts every series of one query into periods at the given
//     times, one frame per period, for a single server before and after.
//   - ExtendToEdges draws each window or period edge to edge.
//
// All three take dashboard variables, which the frontend interpolates before
// the query reaches the backend (see applyTemplateVariables in
// src/datasource.ts), so by now each holds epoch milliseconds or an ISO 8601
// date. Unset means the old behaviour: the dashboard's whole range, one frame
// per series.

// parseQueryTime reads one time a query field holds: epoch milliseconds
// (what a dashboard variable holding a time normally carries, e.g. a custom
// variable "17/05/2026 10:30 : <epoch ms>") or an ISO 8601 / RFC 3339
// date with a time zone. Blank means unset. Anything else, including a
// dashboard variable that didn't resolve ("$cutover"), is a bad request
// naming the field.
func parseQueryTime(field, s string) (time.Time, bool, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false, nil
	}
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.UnixMilli(ms).UTC(), true, nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04Z07:00"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true, nil
		}
	}
	hint := ""
	if strings.Contains(s, "$") {
		hint = " A dashboard variable in it didn't resolve: check its name."
	}
	return time.Time{}, false, badRequestf("%s: can't read %q as a time. Use epoch milliseconds (what a dashboard variable holding a time usually carries) or an ISO 8601 date with a time zone, such as 2026-05-17T10:30:00+02:00.%s", field, s, hint)
}

// parseSplitTimes reads SplitAt: comma-separated times (see parseQueryTime),
// in ascending order. Blank means no split.
func parseSplitTimes(s string) ([]time.Time, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	out := make([]time.Time, 0, len(parts))
	for i, p := range parts {
		if strings.TrimSpace(p) == "" {
			continue
		}
		t, _, err := parseQueryTime(fmt.Sprintf("Split at (time %d)", i+1), p)
		if err != nil {
			return nil, err
		}
		if len(out) > 0 && !t.After(out[len(out)-1]) {
			return nil, badRequestf("Split at: the times must be in ascending order (time %d isn't after the one before it).", i+1)
		}
		out = append(out, t)
	}
	return out, nil
}

// parsePeriodNames reads PeriodNames: comma-separated names, one per period
// (one more than there are split times). Missing names become "Period N";
// extra names are an error, because they mean the names and times are out of
// step.
func parsePeriodNames(s string, periods int) ([]string, error) {
	var given []string
	if strings.TrimSpace(s) != "" {
		for _, p := range strings.Split(s, ",") {
			given = append(given, strings.TrimSpace(p))
		}
	}
	if len(given) > periods {
		return nil, badRequestf("Period names: %d names for %d periods (one more period than there are split times).", len(given), periods)
	}
	out := make([]string, periods)
	for i := range out {
		if i < len(given) && given[i] != "" {
			out[i] = given[i]
		} else {
			out[i] = fmt.Sprintf("Period %d", i+1)
		}
	}
	return out, nil
}

// perfRange is the time range one performance query reads, with which edges
// a window set (rather than the dashboard). A window's end is exclusive, so
// two queries sharing a boundary (one ending and the next starting at
// ${cutover}) never both show the sample at that instant; the dashboard's
// own end stays inclusive, as it always was.
type perfRange struct {
	From, To       time.Time
	FromSet, ToSet bool // set by the query's window, not the dashboard
}

// windowRange narrows the dashboard range to a query's window. ok is false
// when the window doesn't overlap the dashboard range at all.
func windowRange(dashFrom, dashTo, winFrom, winTo time.Time, fromSet, toSet bool) (perfRange, bool) {
	r := perfRange{From: dashFrom, To: dashTo}
	if fromSet && winFrom.After(r.From) {
		r.From, r.FromSet = winFrom, true
	}
	if toSet && winTo.Before(r.To) {
		r.To, r.ToSet = winTo, true
	}
	if r.ToSet {
		return r, r.From.Before(r.To)
	}
	return r, !r.From.After(r.To)
}

// perfPeriod is one period of a split series: [Start, End), named.
type perfPeriod struct {
	Name           string
	Start, End     time.Time
	StartSet       bool // Start is a split time or window start, not the dashboard's
	EndSet         bool // End is a split time or window end, not the dashboard's
	EndIsExclusive bool
}

// buildPeriods turns the query range and split times into periods. Split
// times outside the range are kept as names but give empty periods, which
// produce no frame, so period names stay attached to the same stretch of
// time whatever range the dashboard shows. Without split times it is the
// one range itself, unnamed.
func buildPeriods(r perfRange, splits []time.Time, names []string) []perfPeriod {
	if len(splits) == 0 {
		return []perfPeriod{{Start: r.From, End: r.To, StartSet: r.FromSet, EndSet: r.ToSet, EndIsExclusive: r.ToSet}}
	}
	periods := make([]perfPeriod, 0, len(splits)+1)
	for i := 0; i <= len(splits); i++ {
		p := perfPeriod{Name: names[i], Start: r.From, End: r.To, StartSet: r.FromSet, EndSet: r.ToSet, EndIsExclusive: r.ToSet}
		if i > 0 && splits[i-1].After(r.From) {
			p.Start, p.StartSet = splits[i-1], true
		}
		if i < len(splits) && splits[i].Before(r.To) {
			p.End, p.EndSet, p.EndIsExclusive = splits[i], true, true
		}
		periods = append(periods, p)
	}
	return periods
}

// contains reports whether t falls in the period.
func (p perfPeriod) contains(t time.Time) bool {
	if t.Before(p.Start) {
		return false
	}
	if p.EndIsExclusive {
		return t.Before(p.End)
	}
	return !t.After(p.End)
}

// splitPoints partitions one series' time-ordered points into the periods.
// Every point lands in at most one period (periods are half-open), and a
// point outside every period (only possible outside the query range) is
// dropped.
func splitPoints(points []perfPoint, periods []perfPeriod) [][]perfPoint {
	out := make([][]perfPoint, len(periods))
	for _, pt := range points {
		for i, p := range periods {
			if p.contains(pt.t) {
				out[i] = append(out[i], pt)
				break
			}
		}
	}
	return out
}

// extendToEdges draws a period's series edge to edge: when a period starts
// or ends at a split time or window edge, its own nearest sample is repeated
// at that edge, so adjacent periods meet at the boundary instead of leaving
// a gap as wide as the data interval (a whole day with daily data). It never
// borrows a value from the next period, so a period's Max, Min and Last stay
// its own; Mean and Count gain the repeated samples. A dashboard edge is
// never extended to, and a period with no samples stays empty.
//
// It only closes the gap the data's own interval leaves, never a real hole:
// the nearest sample has to be within one interval of the edge. bucket is
// the grain's width (an hour, a day); 0 means raw, where the interval is the
// spacing between the nearest sample and its neighbour (at least the nominal
// raw interval). A server that stopped reporting before a cutover keeps its
// gap.
func extendToEdges(points []perfPoint, p perfPeriod, bucket time.Duration) []perfPoint {
	if len(points) == 0 {
		return points
	}
	limit := func(nearest, neighbour int) time.Duration {
		if bucket > 0 {
			return bucket
		}
		d := rawNominalSampleInterval
		if neighbour >= 0 && neighbour < len(points) {
			if gap := points[nearest].t.Sub(points[neighbour].t).Abs(); gap > d {
				d = gap
			}
		}
		return d
	}
	out := points
	first, last := points[0], points[len(points)-1]
	if p.StartSet && first.t.After(p.Start) && first.t.Sub(p.Start) <= limit(0, 1) {
		out = append([]perfPoint{{t: p.Start, v: first.v}}, out...)
	}
	if p.EndSet {
		// The end is exclusive, so the repeated sample sits just inside it; a
		// millisecond is below anything a graph can show.
		edge := p.End.Add(-time.Millisecond)
		if last.t.Before(edge) && p.End.Sub(last.t) <= limit(len(points)-1, len(points)-2) {
			out = append(out, perfPoint{t: edge, v: last.v})
		}
	}
	return out
}

// sortPoints puts a series' points in time order (the timeseries-multi
// contract), stable so equal timestamps keep their order.
func sortPoints(points []perfPoint) {
	sort.SliceStable(points, func(i, j int) bool { return points[i].t.Before(points[j].t) })
}
