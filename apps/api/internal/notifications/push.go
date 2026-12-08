package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/dsek-lth/web/apps/api/internal/metrics"
)

// expoPushEndpoint is Expo's push API. It needs no access token, so
// sending is a plain HTTP POST.
const expoPushEndpoint = "https://exp.host/--/api/v2/push/send"

// expoChunkSize is the most messages Expo takes in one request.
const expoChunkSize = 100

// expoConcurrentChunks is how many requests to Expo are in flight at once,
// well under its limit of 600 messages a second.
const expoConcurrentChunks = 4

type pushMessage struct {
	Token string
	Title string
	Body  string
	Link  string
	Badge int
}

type expoPushMessage struct {
	To        string         `json:"to"`
	Title     string         `json:"title"`
	Body      string         `json:"body"`
	ChannelID string         `json:"channelId"`
	Data      map[string]any `json:"data"`
	Sound     string         `json:"sound"`
	Priority  string         `json:"priority"`
	Badge     int            `json:"badge"`
}

// isExpoPushToken checks a token looks like an Expo push token.
func isExpoPushToken(token string) bool {
	return strings.HasPrefix(token, "ExponentPushToken[") ||
		strings.HasPrefix(token, "ExpoPushToken[")
}

// sendPush sends to the valid-looking tokens in chunks. Best-effort: a
// failure is logged, since the in-app notifications are saved by then.
// With pushMock nothing is sent.
func (s *Service) sendPush(ctx context.Context, messages []pushMessage) {
	if s.pushMock {
		slog.Info("notifications: mock push - pretending to send", "messages", len(messages))
		return
	}

	var payload []expoPushMessage
	for _, m := range messages {
		if !isExpoPushToken(m.Token) {
			continue
		}
		payload = append(payload, expoPushMessage{
			To: m.Token, Title: m.Title, Body: m.Body, ChannelID: "default",
			Data: map[string]any{"link": m.Link}, Sound: "default",
			Priority: "high", Badge: m.Badge,
		})
	}
	if len(payload) == 0 {
		return
	}

	client := &http.Client{Timeout: 10 * time.Second}
	start := time.Now()
	chunks := make([][]expoPushMessage, 0, (len(payload)+expoChunkSize-1)/expoChunkSize)
	for i := 0; i < len(payload); i += expoChunkSize {
		chunks = append(chunks, payload[i:min(i+expoChunkSize, len(payload))])
	}
	// A few chunks at a time: one after another, an announcement to every
	// member waited for each of Expo's 0.3-0.8 s answers in turn.
	results := make([]chunkResult, len(chunks))
	var group errgroup.Group
	group.SetLimit(expoConcurrentChunks)
	for i, chunk := range chunks {
		group.Go(func() error {
			results[i] = sendPushChunk(ctx, client, s.pushEndpoint, chunk)
			return nil
		})
	}
	_ = group.Wait()

	failed, failedChunks := 0, 0
	var unregistered []string
	for _, result := range results {
		failed += result.failed
		if result.chunkFailed {
			failedChunks++
		}
		unregistered = append(unregistered, result.unregistered...)
	}
	metrics.PushSent(len(payload), failed, failedChunks, time.Since(start))
	if failed > 0 {
		slog.Warn(
			"notifications: some push messages failed",
			"failed",
			failed,
			"total",
			len(payload),
		)
	}
	// Tokens of uninstalled apps would only fail again next time.
	if len(unregistered) > 0 {
		if err := s.queries.DeleteExpoTokens(ctx, unregistered); err != nil {
			slog.Error("notifications: delete unregistered push tokens", "err", err)
		}
	}
}

// chunkResult is how one request to Expo went.
type chunkResult struct {
	// failed counts the chunk's messages that weren't sent.
	failed int
	// chunkFailed is set when the request as a whole failed.
	chunkFailed  bool
	unregistered []string
}

// sendPushChunk sends one request of at most expoChunkSize messages.
func sendPushChunk(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	chunk []expoPushMessage,
) chunkResult {
	whole := chunkResult{failed: len(chunk), chunkFailed: true}
	body, err := json.Marshal(chunk)
	if err != nil {
		slog.Error("notifications: marshal push chunk", "err", err)
		return whole
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		endpoint,
		bytes.NewReader(body),
	)
	if err != nil {
		slog.Error("notifications: build push request", "err", err)
		return whole
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		slog.Error("notifications: send push chunk", "err", err)
		return whole
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		slog.Error("notifications: push chunk failed", "status", response.StatusCode)
		return whole
	}
	// An accepted chunk can still hold individual messages that failed.
	var receipt expoPushResponse
	if err := json.NewDecoder(response.Body).Decode(&receipt); err != nil {
		slog.Error("notifications: decode push response", "err", err)
		return chunkResult{}
	}
	var result chunkResult
	for _, ticket := range receipt.Data {
		if ticket.Status != "error" {
			continue
		}
		result.failed++
		slog.Warn(
			"notifications: push failed",
			"error",
			ticket.Details.Error,
			"message",
			ticket.Message,
		)
	}
	result.unregistered = unregisteredTokens(receipt.Data)
	return result
}

type expoPushTicket struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Details struct {
		Error         string `json:"error"`
		ExpoPushToken string `json:"expoPushToken"`
	} `json:"details"`
}

type expoPushResponse struct {
	Data []expoPushTicket `json:"data"`
}

// unregisteredTokens picks out the tokens Expo reports as no longer
// belonging to an installed app.
func unregisteredTokens(tickets []expoPushTicket) []string {
	var tokens []string
	for _, t := range tickets {
		if t.Status == "error" && t.Details.Error == "DeviceNotRegistered" &&
			t.Details.ExpoPushToken != "" {
			tokens = append(tokens, t.Details.ExpoPushToken)
		}
	}
	return tokens
}
