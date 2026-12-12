package scom

import (
	"strings"
	"testing"
	"time"
)

func ts(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t.UTC()
}

func TestParseQueryTime(t *testing.T) {
	cases := []struct {
		in      string
		want    time.Time
		set     bool
		wantErr string
	}{
		{"", time.Time{}, false, ""},
		{"   ", time.Time{}, false, ""},
		{"1778977800000", ts("2026-05-17T00:30:00Z"), true, ""}, // as a custom variable holding a time carries it
		{" 1778977800000 ", ts("2026-05-17T00:30:00Z"), true, ""},
		{"2026-05-17T02:30:00+02:00", ts("2026-05-17T00:30:00Z"), true, ""},
		{"2026-05-17T00:30:00.250Z", ts("2026-05-17T00:30:00.250Z"), true, ""},
		{"2026-05-17T02:30+02:00", ts("2026-05-17T00:30:00Z"), true, ""},
		{"$cutover", time.Time{}, false, "didn't resolve"},
		{"${cutover}", time.Time{}, false, "didn't resolve"},
		{"17/05/2026 02:30", time.Time{}, false, "can't read"},
		{"2026-05-17T02:30:00", time.Time{}, false, "can't read"}, // no time zone
	}
	for _, c := range cases {
		got, set, err := parseQueryTime("Time window From", c.in)
		if c.wantErr != "" {
			if !IsBadRequest(err) || !strings.Contains(err.Error(), c.wantErr) || !strings.Contains(err.Error(), "Time window From") {
				t.Errorf("parseQueryTime(%q): got %v, want a bad request naming the field and containing %q", c.in, err, c.wantErr)
			}
			continue
		}
		if err != nil || set != c.set || !got.Equal(c.want) {
			t.Errorf("parseQueryTime(%q) = (%v, %v, %v), want (%v, %v)", c.in, got, set, err, c.want, c.set)
		}
	}
}

func TestParseSplitTimes(t *testing.T) {
	got, err := parseSplitTimes("1778977800000, 1780187400000,,1780911000000")
	if err != nil || len(got) != 3 || !got[0].Equal(ts("2026-05-17T00:30:00Z")) || !got[2].Equal(ts("2026-06-08T09:30:00Z")) {
		t.Fatalf("parseSplitTimes = %v, %v", got, err)
	}
	if got, err := parseSplitTimes(" "); err != nil || got != nil {
		t.Errorf("blank split = %v, %v, want none", got, err)
	}
	if _, err := parseSplitTimes("1780187400000,1778977800000"); !IsBadRequest(err) || !strings.Contains(err.Error(), "ascending") {
		t.Errorf("descending split: got %v, want a bad request about order", err)
	}
	if _, err := parseSplitTimes("1778977800000,1778977800000"); !IsBadRequest(err) {
		t.Errorf("repeated split time: got %v, want a bad request", err)
	}
	if _, err := parseSplitTimes("1778977800000,$cutover2"); !IsBadRequest(err) || !strings.Contains(err.Error(), "time 2") {
		t.Errorf("unresolved variable: got %v, want a bad request naming time 2", err)
	}
}

func TestParsePeriodNames(t *testing.T) {
	got, err := parsePeriodNames("Before, Middle ,,After", 4)
	want := []string{"Before", "Middle", "Period 3", "After"}
	if err != nil || strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("parsePeriodNames = %v, %v, want %v", got, err, want)
	}
	if got, _ := parsePeriodNames("", 2); strings.Join(got, "|") != "Period 1|Period 2" {
		t.Errorf("no names = %v", got)
	}
	if _, err := parsePeriodNames("a,b,c", 2); !IsBadRequest(err) {
		t.Errorf("too many names: got %v, want a bad request", err)
	}
}

func TestWindowRange(t *testing.T) {
	dashFrom, dashTo := ts("2026-05-10T00:00:00Z"), ts("2026-06-10T00:00:00Z")
	cut := ts("2026-05-17T00:30:00Z")

	r, ok := windowRange(dashFrom, dashTo, time.Time{}, time.Time{}, false, false)
	if !ok || !r.From.Equal(dashFrom) || !r.To.Equal(dashTo) || r.FromSet || r.ToSet {
		t.Errorf("no window = %+v %v, want the dashboard range", r, ok)
	}
	r, ok = windowRange(dashFrom, dashTo, time.Time{}, cut, false, true)
	if !ok || !r.To.Equal(cut) || !r.ToSet || r.FromSet {
		t.Errorf("window to cutover = %+v %v", r, ok)
	}
	r, ok = windowRange(dashFrom, dashTo, cut, time.Time{}, true, false)
	if !ok || !r.From.Equal(cut) || !r.FromSet || r.ToSet {
		t.Errorf("window from cutover = %+v %v", r, ok)
	}
	// a window edge outside the dashboard range is the dashboard's edge, not the window's
	r, ok = windowRange(dashFrom, dashTo, ts("2026-01-01T00:00:00Z"), ts("2027-01-01T00:00:00Z"), true, true)
	if !ok || r.FromSet || r.ToSet || !r.From.Equal(dashFrom) || !r.To.Equal(dashTo) {
		t.Errorf("wide window = %+v %v, want the dashboard range with no window edges", r, ok)
	}
	// entirely before / after the dashboard range
	if _, ok := windowRange(dashFrom, dashTo, time.Time{}, ts("2026-05-01T00:00:00Z"), false, true); ok {
		t.Error("a window ending before the dashboard range should not overlap")
	}
	if _, ok := windowRange(dashFrom, dashTo, ts("2026-06-20T00:00:00Z"), time.Time{}, true, false); ok {
		t.Error("a window starting after the dashboard range should not overlap")
	}
	if _, ok := windowRange(dashFrom, dashTo, time.Time{}, dashFrom, false, true); ok {
		t.Error("a window ending exactly at the dashboard start is empty (the end is exclusive)")
	}
}

func TestBuildPeriodsAndSplit(t *testing.T) {
	r := perfRange{From: ts("2026-05-10T00:00:00Z"), To: ts("2026-06-10T00:00:00Z")}
	c1, c2 := ts("2026-05-17T00:30:00Z"), ts("2026-06-01T00:30:00Z")
	periods := buildPeriods(r, []time.Time{c1, c2}, []string{"Before", "Between", "After"})
	if len(periods) != 3 {
		t.Fatalf("got %d periods", len(periods))
	}
	if periods[0].StartSet || !periods[0].EndSet || !periods[1].StartSet || !periods[1].EndSet || !periods[2].StartSet || periods[2].EndSet {
		t.Errorf("edge flags wrong: %+v", periods)
	}

	points := []perfPoint{
		{t: ts("2026-05-16T23:00:00Z"), v: 1},
		{t: c1, v: 2}, // exactly at the split: belongs to the later period only
		{t: ts("2026-05-30T00:00:00Z"), v: 3},
		{t: c2, v: 4},
		{t: r.To, v: 5}, // the dashboard end stays inclusive
	}
	parts := splitPoints(points, periods)
	got := [][]float64{}
	for _, p := range parts {
		var vs []float64
		for _, pt := range p {
			vs = append(vs, pt.v)
		}
		got = append(got, vs)
	}
	if len(got[0]) != 1 || got[0][0] != 1 || len(got[1]) != 2 || got[1][0] != 2 || got[1][1] != 3 || len(got[2]) != 2 || got[2][0] != 4 || got[2][1] != 5 {
		t.Errorf("split = %v, want [[1] [2 3] [4 5]]", got)
	}

	// split times outside the range: the names stay with their stretch of time, the out-of-range periods are empty
	narrow := perfRange{From: ts("2026-05-20T00:00:00Z"), To: ts("2026-05-25T00:00:00Z")}
	ps := buildPeriods(narrow, []time.Time{c1, c2}, []string{"Before", "Between", "After"})
	parts = splitPoints([]perfPoint{{t: ts("2026-05-21T00:00:00Z"), v: 9}}, ps)
	if len(parts[0]) != 0 || len(parts[1]) != 1 || len(parts[2]) != 0 {
		t.Errorf("narrow range split = %v, want the sample in Between only", parts)
	}
	if ps[1].StartSet || ps[1].EndSet {
		t.Errorf("Between inside a narrower dashboard range has no split edges: %+v", ps[1])
	}
}

func TestExtendToEdges(t *testing.T) {
	c1, c2 := ts("2026-05-17T00:30:00Z"), ts("2026-06-01T00:30:00Z")
	mid := perfPeriod{Start: c1, End: c2, StartSet: true, EndSet: true, EndIsExclusive: true}
	points := []perfPoint{{t: ts("2026-05-18T00:00:00Z"), v: 5}, {t: ts("2026-05-30T00:00:00Z"), v: 9}}
	out := extendToEdges(points, mid, 30*24*time.Hour)
	if len(out) != 4 || !out[0].t.Equal(c1) || out[0].v != 5 || !out[3].t.Equal(c2.Add(-time.Millisecond)) || out[3].v != 9 {
		t.Fatalf("extended = %+v", out)
	}
	maxOf := func(ps []perfPoint) float64 {
		m := ps[0].v
		for _, p := range ps {
			if p.v > m {
				m = p.v
			}
		}
		return m
	}
	if maxOf(out) != maxOf(points) || out[len(out)-1].v != points[len(points)-1].v || out[1].v != points[0].v {
		t.Errorf("extending changed Max or Last: %+v", out)
	}
	if !contains(mid, out) {
		t.Errorf("extended points must stay inside the period: %+v", out)
	}

	// dashboard edges are never extended to, and an empty period stays empty
	open := perfPeriod{Start: ts("2026-05-01T00:00:00Z"), End: ts("2026-06-10T00:00:00Z")}
	if out := extendToEdges(points, open, 30*24*time.Hour); len(out) != 2 {
		t.Errorf("dashboard edges extended: %+v", out)
	}
	if out := extendToEdges(nil, mid, time.Hour); len(out) != 0 {
		t.Errorf("empty period got points: %+v", out)
	}
	// a sample already on the edge isn't repeated
	onEdge := []perfPoint{{t: c1, v: 1}}
	if out := extendToEdges(onEdge, perfPeriod{Start: c1, End: c2, StartSet: true, EndIsExclusive: true}, time.Hour); len(out) != 1 {
		t.Errorf("sample on the start edge repeated: %+v", out)
	}
}

func TestExtendToEdgesOnlyClosesTheIntervalGap(t *testing.T) {
	cut := ts("2026-05-17T00:30:00Z")
	before := perfPeriod{Start: ts("2026-05-10T00:00:00Z"), End: cut, EndSet: true, EndIsExclusive: true}
	after := perfPeriod{Start: cut, End: ts("2026-05-24T00:00:00Z"), StartSet: true}

	// hourly: the last bucket starts 30 minutes before the cut, inside one hour: extended
	hourly := []perfPoint{{t: ts("2026-05-16T23:00:00Z"), v: 1}, {t: ts("2026-05-17T00:00:00Z"), v: 2}}
	if out := extendToEdges(hourly, before, time.Hour); len(out) != 3 {
		t.Errorf("hourly within one bucket not extended: %+v", out)
	}
	// hourly: the server stopped reporting 5 hours before the cut: left alone
	stopped := []perfPoint{{t: ts("2026-05-16T18:00:00Z"), v: 1}, {t: ts("2026-05-16T19:00:00Z"), v: 2}}
	if out := extendToEdges(stopped, before, time.Hour); len(out) != 2 {
		t.Errorf("a 5-hour hole was bridged: %+v", out)
	}
	// daily: up to a day either side is the interval, not a hole
	daily := []perfPoint{{t: ts("2026-05-17T14:00:00Z"), v: 3}}
	if out := extendToEdges(daily, after, 24*time.Hour); len(out) != 2 || !out[0].t.Equal(cut) {
		t.Errorf("daily within one bucket not extended: %+v", out)
	}

	// raw, 5-minute samples: the first sample 3 minutes after the cut is extended back to it...
	raw := []perfPoint{{t: cut.Add(3 * time.Minute), v: 4}, {t: cut.Add(8 * time.Minute), v: 5}}
	if out := extendToEdges(raw, after, 0); len(out) != 3 {
		t.Errorf("raw within one interval not extended: %+v", out)
	}
	// ...but not one 53 minutes after it (a real hole in 5-minute data)
	late := []perfPoint{{t: cut.Add(53 * time.Minute), v: 4}, {t: cut.Add(58 * time.Minute), v: 5}}
	if out := extendToEdges(late, after, 0); len(out) != 2 {
		t.Errorf("raw 53-minute hole bridged: %+v", out)
	}
	// raw with a slower rule (15-minute samples): its own spacing is the interval
	slow := []perfPoint{{t: cut.Add(-40 * time.Minute), v: 1}, {t: cut.Add(-25 * time.Minute), v: 2}, {t: cut.Add(-10 * time.Minute), v: 3}}
	if out := extendToEdges(slow, before, 0); len(out) != 4 {
		t.Errorf("raw 10 minutes from the cut with 15-minute spacing not extended: %+v", out)
	}
	slowGap := []perfPoint{{t: cut.Add(-50 * time.Minute), v: 1}, {t: cut.Add(-35 * time.Minute), v: 2}, {t: cut.Add(-20 * time.Minute), v: 3}}
	if out := extendToEdges(slowGap, before, 0); len(out) != 3 {
		t.Errorf("raw 20 minutes from the cut with 15-minute spacing extended: %+v", out)
	}
	// raw, a single sample: the nominal raw interval applies
	if out := extendToEdges([]perfPoint{{t: cut.Add(-4 * time.Minute), v: 1}}, before, 0); len(out) != 2 {
		t.Errorf("single raw sample 4 minutes from the cut not extended: %+v", out)
	}
	if out := extendToEdges([]perfPoint{{t: cut.Add(-40 * time.Minute), v: 1}}, before, 0); len(out) != 1 {
		t.Errorf("single raw sample 40 minutes from the cut extended: %+v", out)
	}
}

func contains(p perfPeriod, points []perfPoint) bool {
	for _, pt := range points {
		if !p.contains(pt.t) {
			return false
		}
	}
	return true
}

func TestPerfFramesForPeriods(t *testing.T) {
	c1 := ts("2026-05-17T00:30:00Z")
	series := map[perfSeriesKey][]perfPoint{
		{counterRowID: 1, entityRowID: 10}: {
			{t: ts("2026-05-17T01:00:00Z"), v: 3}, // out of order on purpose
			{t: ts("2026-05-16T23:00:00Z"), v: 1},
			{t: ts("2026-05-17T00:00:00Z"), v: 2},
		},
	}
	counters := map[int64]perfCounterMeta{1: {object: "Processor Information", counter: "% Processor Time", instance: "_Total"}}
	entities := map[int64]perfEntityMeta{10: {guid: "g-10", name: "SRV1.example.test", host: "SRV1.example.test"}}
	r := perfRange{From: ts("2026-05-16T00:00:00Z"), To: ts("2026-05-18T00:00:00Z")}
	periods := buildPeriods(r, []time.Time{c1}, []string{"Before", "After"})

	frames, _, _ := perfFramesForPeriods(series, counters, entities, "", false, periods, true, false, time.Hour)
	if len(frames) != 2 {
		t.Fatalf("got %d frames, want 2 (one per period)", len(frames))
	}
	if got := frames[0].Fields[1].Config.DisplayNameFromDS; got != "Processor Information - % Processor Time [_Total] (SRV1.example.test) · Before" {
		t.Errorf("default legend = %q", got)
	}
	if frames[0].Fields[1].Labels["period"] != "Before" || frames[1].Fields[1].Labels["period"] != "After" {
		t.Errorf("period labels = %v / %v", frames[0].Fields[1].Labels, frames[1].Fields[1].Labels)
	}
	if frames[0].Fields[0].Len() != 2 || frames[1].Fields[0].Len() != 1 {
		t.Errorf("rows per period = %d / %d, want 2 / 1", frames[0].Fields[0].Len(), frames[1].Fields[0].Len())
	}
	if v, _ := frames[0].Fields[1].ConcreteAt(0); v.(float64) != 1 {
		t.Errorf("first point of Before = %v, want 1 (points sorted by time)", v)
	}

	frames, _, _ = perfFramesForPeriods(series, counters, entities, "{{host}} ({{period}})", false, periods, true, false, time.Hour)
	if got := frames[1].Fields[1].Config.DisplayNameFromDS; got != "SRV1.example.test (After)" {
		t.Errorf("{{period}} legend = %q", got)
	}
	frames, _, _ = perfFramesForPeriods(series, counters, entities, "{{host}}", false, periods, true, false, time.Hour)
	if got := frames[1].Fields[1].Config.DisplayNameFromDS; got != "SRV1.example.test · After" {
		t.Errorf("legend without {{period}} = %q, want the period appended", got)
	}

	// extended: each period reaches the split time with its own values
	frames, _, _ = perfFramesForPeriods(series, counters, entities, "", false, periods, true, true, time.Hour)
	before, after := frames[0], frames[1]
	if before.Fields[0].Len() != 3 || after.Fields[0].Len() != 2 {
		t.Fatalf("extended rows = %d / %d, want 3 / 2", before.Fields[0].Len(), after.Fields[0].Len())
	}
	if lastT, _ := before.Fields[0].ConcreteAt(2); !lastT.(time.Time).Equal(c1.Add(-time.Millisecond)) {
		t.Errorf("Before ends at %v, want just before the split", lastT)
	}
	if lastV, _ := before.Fields[1].ConcreteAt(2); lastV.(float64) != 2 {
		t.Errorf("Before's edge value = %v, want its own last sample (2)", lastV)
	}
	if firstT, _ := after.Fields[0].ConcreteAt(0); !firstT.(time.Time).Equal(c1) {
		t.Errorf("After starts at %v, want the split time", firstT)
	}

	// a window without a split: extend reaches the window's end, not past it, and adds no period label
	win := buildPeriods(perfRange{From: r.From, To: c1, ToSet: true}, nil, nil)
	before3 := map[perfSeriesKey][]perfPoint{{counterRowID: 1, entityRowID: 10}: {{t: ts("2026-05-16T23:00:00Z"), v: 1}, {t: ts("2026-05-17T00:00:00Z"), v: 2}}}
	frames, _, _ = perfFramesForPeriods(before3, counters, entities, "", false, win, false, true, time.Hour)
	if len(frames) != 1 || frames[0].Fields[0].Len() != 3 {
		t.Fatalf("window + extend: %d frames", len(frames))
	}
	if lastT, _ := frames[0].Fields[0].ConcreteAt(2); !lastT.(time.Time).Equal(c1.Add(-time.Millisecond)) {
		t.Errorf("window + extend ends at %v, want just before the window end", lastT)
	}
	if firstT, _ := frames[0].Fields[0].ConcreteAt(0); !firstT.(time.Time).Equal(ts("2026-05-16T23:00:00Z")) {
		t.Errorf("window + extend moved the start to %v; the dashboard start must not be extended to", firstT)
	}
	if _, ok := frames[0].Fields[1].Labels["period"]; ok {
		t.Error("a window without a split must not get a period label")
	}

	// no periods: identical to perfFrames, no period label
	plain, _, _ := perfFramesForPeriods(series, counters, entities, "", false, nil, false, false, time.Hour)
	old, _, _ := perfFrames(series, counters, entities, "", false)
	if len(plain) != 1 || len(old) != 1 || plain[0].Fields[1].Config.DisplayNameFromDS != old[0].Fields[1].Config.DisplayNameFromDS {
		t.Errorf("unsplit frames differ from perfFrames")
	}
	if _, ok := plain[0].Fields[1].Labels["period"]; ok {
		t.Error("an unsplit series must not get a period label")
	}
}

func TestBuildPerformanceQueryRangeExclusiveEnd(t *testing.T) {
	from, to := ts("2026-05-10T00:00:00Z"), ts("2026-05-17T00:30:00Z")
	q, _, err := buildPerformanceQueryRange([]int64{1}, "", "", nil, AggregationHourly, "", from, to, true)
	if err != nil || !strings.Contains(q, "p.DateTime >= @from AND p.DateTime < @to") {
		t.Errorf("exclusive end query = %v\n%s", err, q)
	}
	q, _, _ = buildPerformanceQueryRange([]int64{1}, "", "", nil, AggregationHourly, "", from, to, false)
	if !strings.Contains(q, "p.DateTime >= @from AND p.DateTime <= @to") {
		t.Errorf("inclusive end query changed:\n%s", q)
	}
}

func TestQueryModelTimeWindow(t *testing.T) {
	ok := QueryModel{QueryType: QueryTypePerformance, TimeFrom: "1778977800000", TimeTo: "1780187400000", SplitAt: "1779102800000", PeriodNames: "A,B"}
	if err := ok.validate(); err != nil {
		t.Errorf("valid window: %v", err)
	}
	o, _ := ok.timeWindow()
	if !o.fromSet || !o.toSet || len(o.splits) != 1 || strings.Join(o.names, ",") != "A,B" {
		t.Errorf("timeWindow = %+v", o)
	}
	backwards := QueryModel{QueryType: QueryTypePerformance, TimeFrom: "1780187400000", TimeTo: "1778977800000"}
	if err := backwards.validate(); !IsBadRequest(err) {
		t.Errorf("From after To: got %v, want a bad request", err)
	}
	unresolved := QueryModel{QueryType: QueryTypePerformance, TimeTo: "$cutover"}
	if err := unresolved.validate(); !IsBadRequest(err) || !strings.Contains(err.Error(), "Time window To") {
		t.Errorf("unresolved variable: got %v", err)
	}
	// other query types ignore the fields
	alerts := QueryModel{QueryType: QueryTypeAlerts, TimeTo: "$cutover"}
	if err := alerts.validate(); err != nil {
		t.Errorf("alerts query with a window field: %v", err)
	}
	// unset keeps the old behaviour
	plain := QueryModel{QueryType: QueryTypePerformance}
	if o, err := plain.timeWindow(); err != nil || o.fromSet || o.toSet || o.splits != nil {
		t.Errorf("unset window = %+v, %v", o, err)
	}
}
