package firewalla

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestAlarmsService_Archive(t *testing.T) {
	c, mux, teardown := newTestServer(t)
	defer teardown()
	called := false
	mux.HandleFunc("/v2/alarms/G1/7/archive", func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != "POST" {
			t.Errorf("method = %s", r.Method)
		}
	})
	if err := c.Alarms.Archive(context.Background(), "G1", "7"); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if !called {
		t.Error("endpoint not called")
	}
}

func TestAlarmsService_Mute(t *testing.T) {
	c, mux, teardown := newTestServer(t)
	defer teardown()
	mux.HandleFunc("/v2/alarms/G1/7/mute", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("method = %s", r.Method)
		}
		body, _ := io.ReadAll(r.Body)
		want := `{"target":{"type":"domain","value":"example.com"},"scope":{"type":"all"}}`
		if string(body) != want {
			t.Errorf("body = %s", body)
		}
	})
	err := c.Alarms.Mute(context.Background(), "G1", "7", &AlarmMute{
		Target: MuteTarget{Type: MuteTargetDomain, Value: "example.com"},
		Scope:  MuteScope{Type: MuteScopeAll},
	})
	if err != nil {
		t.Fatalf("Mute: %v", err)
	}
	if err := c.Alarms.Mute(context.Background(), "G1", "7", &AlarmMute{}); err == nil {
		t.Error("expected error for empty mute body")
	}
}

func TestFlow_DecodesDocumentedShape(t *testing.T) {
	// Response example from the Get Flows documentation.
	const raw = `{"ts":1647550615.011,"gid":"G1","protocol":"tcp","direction":"outbound",
		"block":false,"download":1000,"upload":500,"duration":0.77,"category":"shopping",
		"count":1,"region":"CN",
		"device":{"id":"AA:BB:CC:DD:EE:FF","ip":"192.168.210.110","name":"My iPhone","port":"55664"},
		"network":{"id":"n1","name":"Home Office"},"group":{"id":"2","name":"Mobile"},
		"destination":{"id":"firewalla.com","ip":"23.227.38.32","name":"firewalla.com"}}`
	var f Flow
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if f.GID != "G1" || f.Count != 1 || f.Device.Port != "55664" ||
		f.Destination.Name != "firewalla.com" || f.Group.ID != "2" {
		t.Errorf("flow = %+v", f)
	}
}

func TestRule_DecodesDocumentedTimestamps(t *testing.T) {
	const raw = `{"id":"r1","action":"block","status":"paused",
		"ts":1730447709.791,"updateTs":1730447710,"resumeTs":1730447800}`
	var r Rule
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if r.CreatedAt.Unix() != 1730447709 || r.UpdatedAt.Unix() != 1730447710 || r.ResumeAt.Unix() != 1730447800 {
		t.Errorf("rule = %+v", r)
	}
}

func TestAlarm_DecodesTypeSpecificDetails(t *testing.T) {
	const raw = `{"aid":1,"type":14,"status":2,"protocol":"tcp",
		"port":{"devicePort":22,"protocol":"tcp","publicPort":2222},
		"wan":{"name":"wan1","status":3,"active":["wan2"],"switched":true},
		"vpn":{"id":"v1","type":"wg","deviceCount":2},
		"dataPlan":{"quota":1000,"begin":1,"end":2}}`
	var a Alarm
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if a.Status != AlarmStatusArchived || a.Port.PublicPort != 2222 || a.WAN.Status != 3 ||
		a.VPN.DeviceCount != 2 || a.DataPlan.Quota != 1000 {
		t.Errorf("alarm = %+v", a)
	}
}
