package plg_handler_health

import "testing"

func TestSnapshot(t *testing.T) {
	s := snapshot()
	if s["status"] != "ok" {
		t.Errorf("status = %v, want ok", s["status"])
	}
	if _, ok := s["uptime_seconds"]; !ok {
		t.Error("missing uptime_seconds")
	}
	g, ok := s["go"].(map[string]interface{})
	if !ok || g["version"] == "" {
		t.Errorf("missing go.version: %v", s["go"])
	}
	m, ok := s["memory"].(map[string]interface{})
	if !ok || m["alloc_bytes"] == nil {
		t.Errorf("missing memory.alloc_bytes: %v", s["memory"])
	}
}

func TestDiskUsage(t *testing.T) {
	total, free, err := diskUsage(t.TempDir())
	if err != nil {
		t.Fatalf("diskUsage error: %v", err)
	}
	if total > 0 && free > total {
		t.Errorf("free (%d) > total (%d)", free, total)
	}
}
