package gateway

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestFCMDataMergesDefaultPayloadObject(t *testing.T) {
	input := map[string]json.RawMessage{
		"default_payload": json.RawMessage(`{"cs":"secret","count":3,"debug":true}`),
		"url":             json.RawMessage(`"https://example.invalid"`),
		"format":          json.RawMessage(`"event_id_only"`),
		"extra":           json.RawMessage(`"value"`),
	}

	got := fcmData(input)
	want := map[string]string{
		"cs":    "secret",
		"count": "3",
		"debug": "true",
		"extra": "value",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fcmData() = %#v, want %#v", got, want)
	}
}

func TestFCMDataMergesEncodedDefaultPayload(t *testing.T) {
	input := map[string]json.RawMessage{
		"default_payload": json.RawMessage(`"{\"cs\":\"secret\"}"`),
	}

	got := fcmData(input)
	want := map[string]string{"cs": "secret"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fcmData() = %#v, want %#v", got, want)
	}
}

func TestFCMDataFiltersReservedKeys(t *testing.T) {
	input := map[string]json.RawMessage{
		"default_payload": json.RawMessage(`{"cs":"secret","from":"reserved","google.c.a.e":"1","gcm.message_id":"reserved"}`),
		"message_type":    json.RawMessage(`"reserved"`),
	}

	got := fcmData(input)
	want := map[string]string{"cs": "secret"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fcmData() = %#v, want %#v", got, want)
	}
}
