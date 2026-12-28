package main

// store_test.go —— 单元测试：自动登记设备的协议/命名推断与属性能力推断。

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestEdgeProtocolAndName 表驱动测试 edgeProtocol 与 edgeDeviceName 的前缀/协议字段/后 4 位命名规则。
func TestEdgeProtocolAndName(t *testing.T) {
	cases := []struct {
		id       string
		data     map[string]any
		protocol string
		name     string
	}{
		{"zb_c8da29fffe0b5a64", nil, "zigbee", "Zigbee 设备 5a64"},
		{"ble_lamp_01", nil, "ble", "BLE 设备 p_01"},
		{"actuator_01", nil, "ble", "BLE 设备 r_01"},
		{"custom_1", map[string]any{"protocol": "ble"}, "ble", "BLE 设备 om_1"},
	}
	for _, tc := range cases {
		if got := edgeProtocol(tc.id, tc.data); got != tc.protocol {
			t.Fatalf("edgeProtocol(%q) = %q, want %q", tc.id, got, tc.protocol)
		}
		if got := edgeDeviceName(tc.id, tc.protocol); got != tc.name {
			t.Fatalf("edgeDeviceName(%q) = %q, want %q", tc.id, got, tc.name)
		}
	}
}

// TestInferPropertyCapability 表驱动测试 inferPropertyCapability 对各属性类型的推断与动作授权。
func TestInferPropertyCapability(t *testing.T) {
	cases := []struct {
		name     string
		value    any
		typ      string
		unit     string
		action   string
		writable bool
	}{
		{"temperature", 21.0, "number", "degC", "", false},
		{"humidity", 39.0, "number", "%RH", "", false},
		{"illuminance", 120.23, "number", "lux", "", false},
		{"power", true, "boolean", "", "set_power", true},
		{"brightness", 42.0, "number", "%", "set_brightness", true},
		{"contact", false, "boolean", "", "", false},
		{"mode", "auto", "string", "", "", false},
		{"voltage", 3.3, "number", "", "", false},
	}
	for _, tc := range cases {
		cap, action := inferPropertyCapability(tc.name, tc.value)
		if cap.Type != tc.typ || cap.Unit != tc.unit || cap.Writable != tc.writable || action != tc.action {
			t.Fatalf("inferPropertyCapability(%q) = %+v action=%q", tc.name, cap, action)
		}
	}
}

func TestUpgradeCapabilityProperty(t *testing.T) {
	ep := EndpointCapability{
		Properties: map[string]PropertyCapability{"brightness": {Type: "number", Readable: true, Writable: false}},
		Actions:    []string{"set_power", "set_brightness"},
	}
	upgradeCapabilityProperty(&ep, "brightness", 50.0)
	if got := ep.Properties["brightness"]; !got.Writable || got.Unit != "%" || got.Type != "number" {
		t.Fatalf("brightness capability = %+v", got)
	}
	if len(ep.Actions) != 2 {
		t.Fatalf("actions duplicated: %v", ep.Actions)
	}
}

func TestCommandParamsAndStateJSON(t *testing.T) {
	falseValue, trueValue := false, true
	zero, fifty, hundred := 0, 50, 100
	cases := []struct {
		value any
		want  string
	}{
		{CommandParams{Power: &falseValue}, `{"power":false}`},
		{CommandParams{Power: &trueValue}, `{"power":true}`},
		{CommandParams{Brightness: &zero}, `{"brightness":0}`},
		{CommandParams{Brightness: &fifty}, `{"brightness":50}`},
		{CommandParams{Brightness: &hundred}, `{"brightness":100}`},
		{CommandState{Power: &falseValue}, `{"power":false}`},
		{CommandState{Power: &trueValue}, `{"power":true}`},
		{CommandState{Brightness: &zero}, `{"brightness":0}`},
		{CommandState{Brightness: &fifty}, `{"brightness":50}`},
		{CommandState{Brightness: &hundred}, `{"brightness":100}`},
	}
	for _, tc := range cases {
		raw, err := json.Marshal(tc.value)
		if err != nil || string(raw) != tc.want {
			t.Fatalf("marshal = %s, %v; want %s", raw, err, tc.want)
		}
		var decoded map[string]any
		if err := json.Unmarshal(raw, &decoded); err != nil || len(decoded) != 1 {
			t.Fatalf("unmarshal %s: %v", raw, err)
		}
		switch tc.value.(type) {
		case CommandParams:
			var roundTrip CommandParams
			if err := json.Unmarshal(raw, &roundTrip); err != nil {
				t.Fatal(err)
			}
			again, _ := json.Marshal(roundTrip)
			if string(again) != tc.want {
				t.Fatalf("CommandParams round trip = %s", again)
			}
		case CommandState:
			var roundTrip CommandState
			if err := json.Unmarshal(raw, &roundTrip); err != nil {
				t.Fatal(err)
			}
			again, _ := json.Marshal(roundTrip)
			if string(again) != tc.want {
				t.Fatalf("CommandState round trip = %s", again)
			}
		}
	}
}

func TestParseCreateCommandRequest(t *testing.T) {
	valid := []string{
		`{"endpoint":"main","action":"set_power","params":{"power":false}}`,
		`{"endpoint":"main","action":"set_power","params":{"power":true},"timeout_ms":5000}`,
		`{"endpoint":"main","action":"set_brightness","params":{"brightness":0}}`,
		`{"endpoint":"main","action":"set_brightness","params":{"brightness":50}}`,
		`{"endpoint":"main","action":"set_brightness","params":{"brightness":100}}`,
	}
	for _, body := range valid {
		if _, msg := parseCreateCommandRequest([]byte(body)); msg != "" {
			t.Errorf("valid request rejected: %s: %s", body, msg)
		}
	}
	invalid := []string{
		`{"endpoint":"main","action":"set_brightness","params":{"brightness":-1}}`,
		`{"endpoint":"main","action":"set_brightness","params":{"brightness":101}}`,
		`{"endpoint":"main","action":"set_brightness","params":{"brightness":50.5}}`,
		`{"endpoint":"main","action":"set_brightness","params":{"brightness":"50"}}`,
		`{"endpoint":"main","action":"set_brightness","params":{"brightness":true}}`,
		`{"endpoint":"main","action":"set_brightness","params":{"brightness":null}}`,
		`{"endpoint":"main","action":"set_brightness","params":{}}`,
		`{"endpoint":"main","action":"not_supported","params":{}}`,
		`{"endpoint":"main","action":"set_power","params":{"power":true},"timeout_ms":99}`,
		`{"endpoint":"main","action":"set_power","params":{"power":true},"timeout_ms":30001}`,
		`{"endpoint":"main","action":"set_power","params":{"power":true},"timeout_ms":500.5}`,
		`{"endpoint":"main","action":"set_power","params":{"power":null}}`,
	}
	for _, body := range invalid {
		if _, msg := parseCreateCommandRequest([]byte(body)); msg == "" {
			t.Errorf("invalid request accepted: %s", body)
		}
	}

	power, _ := parseCreateCommandRequest([]byte(valid[1]))
	brightness, _ := parseCreateCommandRequest([]byte(valid[3]))
	if commandFingerprint(power) == commandFingerprint(brightness) || !strings.Contains(commandFingerprint(brightness), "main|set_brightness|50|5000") {
		t.Fatalf("fingerprints are not distinct: %q / %q", commandFingerprint(power), commandFingerprint(brightness))
	}
}


func TestUpgradeCapabilityComboZigbeeDevice(t *testing.T) {
	ep := EndpointCapability{}
	upgradeCapabilityProperty(&ep, "temperature", 25.02)
	upgradeCapabilityProperty(&ep, "humidity", 42.0)
	upgradeCapabilityProperty(&ep, "illuminance", 47.86)
	upgradeCapabilityProperty(&ep, "power", false)
	if len(ep.Properties) != 4 {
		t.Fatalf("expected 4 properties, got %d", len(ep.Properties))
	}
	if !ep.Properties["power"].Writable {
		t.Fatalf("power must be writable")
	}
	if len(ep.Actions) != 1 || ep.Actions[0] != "set_power" {
		t.Fatalf("expected [set_power], got %v", ep.Actions)
	}
}
