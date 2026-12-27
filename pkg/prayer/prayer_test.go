package prayer

import (
	"testing"
)

func TestGetScheduleBogor(t *testing.T) {
	sched, err := GetSchedule("bogor")
	if err != nil {
		t.Fatalf("GetSchedule failed: %v", err)
	}

	if sched.Fajr == "" || sched.Dhuhr == "" || sched.Asr == "" || sched.Maghrib == "" || sched.Isha == "" {
		t.Errorf("Incomplete prayer timings received: %+v", sched)
	}

	t.Logf("Success! Schedule for %s: Subuh=%s, Dzuhur=%s, Ashar=%s, Maghrib=%s, Isya=%s",
		sched.City, sched.Fajr, sched.Dhuhr, sched.Asr, sched.Maghrib, sched.Isha)
}
