package notifications

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestUnregisteredTokens(t *testing.T) {
	var response expoPushResponse
	raw := `{"data":[
		{"status":"ok","id":"1"},
		{"status":"error","message":"gone","details":{"error":"DeviceNotRegistered","expoPushToken":"ExponentPushToken[a]"}},
		{"status":"error","message":"too big","details":{"error":"MessageTooBig","expoPushToken":"ExponentPushToken[b]"}},
		{"status":"error","message":"gone","details":{"error":"DeviceNotRegistered"}}
	]}`
	if err := json.Unmarshal([]byte(raw), &response); err != nil {
		t.Fatal(err)
	}
	got := unregisteredTokens(response.Data)
	if !slices.Equal(got, []string{"ExponentPushToken[a]"}) {
		t.Errorf("got %v", got)
	}
}
