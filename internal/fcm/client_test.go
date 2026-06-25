package fcm

import (
	"testing"
)

func TestIsRejectedError(t *testing.T) {
	tests := []struct {
		name string
		err  apiError
		want bool
	}{
		{
			name: "unregistered code rejects",
			err:  apiError{Status: "UNREGISTERED", Codes: []string{"UNREGISTERED"}},
			want: true,
		},
		{
			name: "not found rejects",
			err:  apiError{Status: "NOT_FOUND"},
			want: true,
		},
		{
			name: "invalid argument does not reject",
			err:  apiError{Status: "INVALID_ARGUMENT", Codes: []string{"INVALID_ARGUMENT"}},
			want: false,
		},
		{
			name: "sender mismatch does not reject",
			err:  apiError{Status: "SENDER_ID_MISMATCH", Codes: []string{"SENDER_ID_MISMATCH"}},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isRejectedError(tt.err)
			if got != tt.want {
				t.Fatalf("isRejectedError() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDataPayloadSize(t *testing.T) {
	got := dataPayloadSize(map[string]string{
		"event_id": "$event",
		"room_id":  "!room",
	})
	want := len("event_id") + len("$event") + len("room_id") + len("!room")
	if got != want {
		t.Fatalf("dataPayloadSize() = %d, want %d", got, want)
	}
}
