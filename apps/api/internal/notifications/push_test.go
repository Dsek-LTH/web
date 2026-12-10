package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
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

// Chunks go out a few at a time, and every message arrives once.
func TestSendPushSendsChunksConcurrently(t *testing.T) {
	var (
		lock      sync.Mutex
		inFlight  int
		most      int
		received  = map[string]int{}
		requested int
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var chunk []expoPushMessage
		if err := json.NewDecoder(r.Body).Decode(&chunk); err != nil {
			t.Error(err)
		}
		lock.Lock()
		inFlight++
		most = max(most, inFlight)
		requested++
		for _, message := range chunk {
			received[message.To]++
		}
		lock.Unlock()

		// Long enough for the other requests to start meanwhile.
		time.Sleep(50 * time.Millisecond)

		lock.Lock()
		inFlight--
		lock.Unlock()
		tickets := make([]expoPushTicket, len(chunk))
		for i := range tickets {
			tickets[i].Status = "ok"
		}
		_ = json.NewEncoder(w).Encode(expoPushResponse{Data: tickets})
	}))
	t.Cleanup(server.Close)

	const total = 4*expoChunkSize + 50
	messages := make([]pushMessage, total)
	for i := range messages {
		messages[i] = pushMessage{Token: fmt.Sprintf("ExponentPushToken[%d]", i), Title: "t"}
	}
	service := &Service{pushEndpoint: server.URL}
	service.sendPush(context.Background(), messages)

	if requested != 5 {
		t.Errorf("%d requests, want 5", requested)
	}
	if len(received) != total {
		t.Errorf("%d distinct tokens received, want %d", len(received), total)
	}
	for token, count := range received {
		if count != 1 {
			t.Errorf("%s received %d times", token, count)
		}
	}
	if most < 2 || most > expoConcurrentChunks {
		t.Errorf("at most %d requests in flight, want 2 to %d", most, expoConcurrentChunks)
	}
}

func TestSendPushChunkCountsAFailedRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(server.Close)

	chunk := []expoPushMessage{{To: "ExponentPushToken[a]"}, {To: "ExponentPushToken[b]"}}
	got := sendPushChunk(context.Background(), server.Client(), server.URL, chunk)
	if got.failed != 2 || !got.chunkFailed {
		t.Errorf("got %+v, want both messages and the chunk failed", got)
	}
}
