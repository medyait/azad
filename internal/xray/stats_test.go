package xray

import "testing"

func TestStatsDeltaFromAbsoluteCounters(t *testing.T) {
	m := &Manager{}
	m.smu.Lock()
	defer m.smu.Unlock()

	// First reading on a fresh core: everything is new traffic.
	d := m.takeLocked(map[string][2]int64{"a": {10, 20}, "b": {0, 0}})
	if d["a"] != [2]int64{10, 20} {
		t.Fatalf("first reading: %v", d)
	}
	if _, ok := d["b"]; ok {
		t.Errorf("a user with no traffic must not appear: %v", d)
	}
	// Counters grew: only the difference is reported.
	d = m.takeLocked(map[string][2]int64{"a": {15, 20}, "b": {1, 2}})
	if d["a"] != [2]int64{5, 0} || d["b"] != [2]int64{1, 2} {
		t.Fatalf("second reading: %v", d)
	}
	// Nothing new.
	if d = m.takeLocked(map[string][2]int64{"a": {15, 20}, "b": {1, 2}}); len(d) != 0 {
		t.Fatalf("same counters twice must give nothing: %v", d)
	}
	// A counter went down: the core restarted, so the whole value is new.
	d = m.takeLocked(map[string][2]int64{"a": {3, 25}, "b": {1, 2}})
	if d["a"] != [2]int64{3, 5} {
		t.Fatalf("after a counter drop: %v", d)
	}
}

// A read that fails is simply not taken: the next good one returns everything since the last good one.
// With `-reset` that traffic would have been gone.
func TestStatsFailedReadLosesNothing(t *testing.T) {
	m := &Manager{}
	m.smu.Lock()
	defer m.smu.Unlock()
	m.takeLocked(map[string][2]int64{"a": {100, 100}})
	// (a read that fails never reaches takeLocked)
	d := m.takeLocked(map[string][2]int64{"a": {160, 180}})
	if d["a"] != [2]int64{60, 80} {
		t.Fatalf("catch-up after a missed read: %v", d)
	}
}

// Traffic read from a core just before it stops is handed out once, together with the new core's first reading.
func TestStatsCarryAcrossRestart(t *testing.T) {
	m := &Manager{}
	m.smu.Lock()
	m.takeLocked(map[string][2]int64{"a": {100, 100}})
	// final reading of the old core
	last := m.takeLocked(map[string][2]int64{"a": {130, 110}})
	m.carry = last
	m.prev = nil // startLocked: the new core counts from zero
	d := m.takeLocked(map[string][2]int64{"a": {7, 8}})
	m.smu.Unlock()
	if d["a"] != [2]int64{37, 18} {
		t.Fatalf("carry + new core: %v", d)
	}
	m.smu.Lock()
	defer m.smu.Unlock()
	if d = m.takeLocked(map[string][2]int64{"a": {7, 8}}); len(d) != 0 {
		t.Fatalf("the carried traffic was handed out twice: %v", d)
	}
}

// A user that is missing from one reading keeps its reference value.
func TestStatsMissingUserKeepsReference(t *testing.T) {
	m := &Manager{}
	m.smu.Lock()
	defer m.smu.Unlock()
	m.takeLocked(map[string][2]int64{"a": {50, 50}, "b": {5, 5}})
	m.takeLocked(map[string][2]int64{"b": {6, 6}})
	d := m.takeLocked(map[string][2]int64{"a": {60, 50}, "b": {6, 6}})
	if d["a"] != [2]int64{10, 0} {
		t.Fatalf("user that skipped a reading: %v", d)
	}
}
