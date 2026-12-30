package service

import (
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestProcessorLoad(t *testing.T) {
	before, ok := parseProcStat("cpu  100 0 100 700 100 0 0 0 50 0\ncpu0 1 2 3\ncpu1 1 2 3\nintr 5\n")
	if !ok || before.total != 1000 || before.idle != 800 || before.cores != 2 {
		t.Fatalf("sample = %+v, %v", before, ok)
	}
	before.at = time.Unix(100, 0)
	after := processorSample{at: time.Unix(110, 0), total: 2000, idle: 1550, app: 5 * time.Second, cores: 2}
	if machine, app := after.load(before); machine != 25 || app != 25 {
		t.Fatalf("load = %v, %v, want 25, 25", machine, app)
	}
	// Counters that went backwards never produce a negative load.
	if machine, app := before.load(after); machine != 0 || app != 0 {
		t.Fatalf("reversed load = %v, %v", machine, app)
	}
	for _, text := range []string{"", "cpu a b c d\ncpu0 1\n", "intr 5\n"} {
		if _, ok := parseProcStat(text); ok {
			t.Fatalf("%q accepted", text)
		}
	}
}

func TestProcKilobytes(t *testing.T) {
	text := "MemTotal:       2048 kB\nMemAvailable:    512 kB\n"
	if got := procKilobytes(text, "MemAvailable:"); got != 512*1024 {
		t.Fatalf("available = %d", got)
	}
	if got := procKilobytes(text, "VmRSS:"); got != 0 {
		t.Fatalf("missing = %d", got)
	}
}

func TestServerStats(t *testing.T) {
	db := dbtest.New(t)
	svc := NewServerStatsService(store.NewDashboard(db.Pool), t.TempDir())
	stats, err := svc.Stats(db.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Database.Bytes <= 0 || len(stats.Database.Tables) != databaseTableLimit {
		t.Fatalf("database = %+v", stats.Database)
	}
	for i, table := range stats.Database.Tables {
		if table.Name == "" || table.Bytes <= 0 || table.Bytes > stats.Database.Bytes || i > 0 && table.Bytes > stats.Database.Tables[i-1].Bytes {
			t.Fatalf("tables = %+v", stats.Database.Tables)
		}
	}
	system := stats.System
	if system == nil || system.AppMemoryBytes <= 0 || system.MemoryFreeBytes <= 0 || system.MemoryTotalBytes < system.MemoryFreeBytes ||
		system.Cores < 1 || system.DiskTotalBytes < system.DiskFreeBytes || system.DiskTotalBytes <= 0 {
		t.Fatalf("system = %+v", system)
	}
	// A second dashboard reuses the result instead of measuring again.
	at := svc.statsAt
	if _, err := svc.Stats(db.Ctx); err != nil || svc.statsAt != at {
		t.Fatalf("measured again: %v", err)
	}
}
