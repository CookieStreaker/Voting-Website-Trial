// Package http - sse.go implements the Server-Sent Events hub for real-time
// tally streaming. The hub subscribes to Redis Pub/Sub channels and broadcasts
// updates to all connected SSE clients for each election.
//
// Architecture:
//   - Each election has its own Redis Pub/Sub subscription.
//   - When a vote is cast, the VoteService publishes a tally update to
//     the "tally:{election_id}" Redis channel.
//   - The SSE hub receives the message and fans it out to all connected
//     HTTP clients watching that election.
//   - Client disconnects are detected via request context cancellation.
package http

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sync"

	"github.com/redis/go-redis/v9"
)

// SSEHub manages Server-Sent Event connections grouped by election ID.
// It subscribes to Redis Pub/Sub channels and broadcasts tally updates
// to all connected clients.
type SSEHub struct {
	redisClient *redis.Client

	// mu protects the clients map.
	mu sync.RWMutex

	// clients maps election IDs to their set of connected client channels.
	// Each channel receives JSON-encoded tally update strings.
	clients map[string]map[chan string]struct{}
}

// NewSSEHub creates a new SSE hub backed by the provided Redis client.
func NewSSEHub(redisClient *redis.Client) *SSEHub {
	return &SSEHub{
		redisClient: redisClient,
		clients:     make(map[string]map[chan string]struct{}),
	}
}

// Subscribe registers a new SSE client for the specified election and starts
// streaming tally updates. This method blocks until the client disconnects.
//
// It implements the standard SSE protocol:
//   - Content-Type: text/event-stream
//   - Cache-Control: no-cache
//   - Connection: keep-alive
//   - Data is sent as "data: {json}\n\n" frames.
func (hub *SSEHub) Subscribe(w http.ResponseWriter, r *http.Request, electionID string) {
	// Verify the ResponseWriter supports flushing (required for SSE).
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	// Set SSE headers.
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("X-Accel-Buffering", "no") // Disable nginx buffering.

	// Create a buffered channel for this client.
	// Buffer size of 16 prevents slow clients from blocking the broadcast.
	clientCh := make(chan string, 16)

	// Register the client.
	hub.addClient(electionID, clientCh)
	defer hub.removeClient(electionID, clientCh)

	// Ensure the Redis subscription is active for this election.
	hub.ensureSubscription(electionID)

	// Send an initial connection confirmation event.
	fmt.Fprintf(w, "event: connected\ndata: {\"election_id\":%q}\n\n", electionID)
	flusher.Flush()

	log.Printf("[SSE] Client connected for election %s", electionID)

	// Stream events until the client disconnects.
	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			// Client disconnected.
			log.Printf("[SSE] Client disconnected from election %s", electionID)
			return

		case msg, ok := <-clientCh:
			if !ok {
				// Channel was closed.
				return
			}
			// Write the SSE frame.
			fmt.Fprintf(w, "event: tally\ndata: %s\n\n", msg)
			flusher.Flush()
		}
	}
}

// addClient registers a client channel for the specified election.
func (hub *SSEHub) addClient(electionID string, ch chan string) {
	hub.mu.Lock()
	defer hub.mu.Unlock()

	if hub.clients[electionID] == nil {
		hub.clients[electionID] = make(map[chan string]struct{})
	}
	hub.clients[electionID][ch] = struct{}{}
}

// removeClient unregisters a client channel and closes it.
func (hub *SSEHub) removeClient(electionID string, ch chan string) {
	hub.mu.Lock()
	defer hub.mu.Unlock()

	if clients, exists := hub.clients[electionID]; exists {
		delete(clients, ch)
		close(ch)

		// Clean up the election entry if no more clients are connected.
		if len(clients) == 0 {
			delete(hub.clients, electionID)
		}
	}
}

// broadcast sends a message to all connected clients for the specified election.
// Slow clients that cannot receive the message (full buffer) are skipped to
// prevent blocking the broadcast for other clients.
func (hub *SSEHub) broadcast(electionID string, message string) {
	hub.mu.RLock()
	defer hub.mu.RUnlock()

	clients, exists := hub.clients[electionID]
	if !exists {
		return
	}

	for ch := range clients {
		select {
		case ch <- message:
			// Message sent successfully.
		default:
			// Client channel is full; skip to avoid blocking.
			log.Printf("[SSE] Dropped message for slow client on election %s", electionID)
		}
	}
}

// subscriptions tracks which election IDs have active Redis subscriptions
// to avoid duplicate subscriptions.
var (
	activeSubscriptions   = make(map[string]struct{})
	activeSubscriptionsMu sync.Mutex
)

// ensureSubscription starts a Redis Pub/Sub subscription for the given election
// if one doesn't already exist. The subscription runs in a background goroutine
// and broadcasts received messages to all connected SSE clients.
func (hub *SSEHub) ensureSubscription(electionID string) {
	activeSubscriptionsMu.Lock()
	defer activeSubscriptionsMu.Unlock()

	channel := fmt.Sprintf("tally:%s", electionID)

	if _, exists := activeSubscriptions[channel]; exists {
		return // Already subscribed.
	}

	activeSubscriptions[channel] = struct{}{}

	go func() {
		ctx := context.Background()
		pubsub := hub.redisClient.Subscribe(ctx, channel)
		defer pubsub.Close()

		log.Printf("[SSE] Redis subscription started for channel: %s", channel)

		ch := pubsub.Channel()
		for msg := range ch {
			hub.broadcast(electionID, msg.Payload)
		}

		// If we exit the loop, remove the subscription tracking.
		activeSubscriptionsMu.Lock()
		delete(activeSubscriptions, channel)
		activeSubscriptionsMu.Unlock()

		log.Printf("[SSE] Redis subscription ended for channel: %s", channel)
	}()
}
