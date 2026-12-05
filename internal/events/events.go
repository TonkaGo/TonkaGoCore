// Package events is the studio event hub: services publish element and
// job events, connected studio clients receive them as server-sent
// events (Mercure-style; a Redis pub/sub fan-out can slot in behind
// Publish for multi-node setups later).
package events

import (
	"sync"
	"time"
)

// Kind names the element type an event refers to (empty for
// infrastructure events).
const (
	KindDocument = "document"
	KindObject   = "object"
	KindAsset    = "asset"
)

// Event types published by the services (suffix mirrors the action).
const (
	TypeDocumentPublished   = "document.published"
	TypeDocumentUnpublished = "document.unpublished"
	TypeDocumentConverted   = "document.converted"
	TypeDocumentMoved       = "document.moved"
	TypeDocumentRenamed     = "document.renamed"
	TypeDocumentDeleted     = "document.deleted"
	TypeDocumentLocked      = "document.locked"

	TypeObjectSaved   = "object.saved"
	TypeObjectMoved   = "object.moved"
	TypeObjectRenamed = "object.renamed"
	TypeObjectDeleted = "object.deleted"

	TypeAssetUploaded = "asset.uploaded"
	TypeAssetMoved    = "asset.moved"
	TypeAssetRenamed  = "asset.renamed"
	TypeAssetDeleted  = "asset.deleted"

	TypeJobProgress = "job.progress"
	TypeJobDone     = "job.done"
)

// Event is one studio event; Kind+ID identify the affected element so
// clients can refresh exactly the right tree.
type Event struct {
	Type string         `json:"type"`
	Kind string         `json:"kind,omitempty"`
	ID   int64          `json:"id,omitempty"`
	Data map[string]any `json:"data,omitempty"`
	Time time.Time      `json:"time"`
}

// Hub fans out events to subscribers. Publish never blocks: a slow
// subscriber whose buffer is full misses events rather than stalling
// the serving request.
type Hub struct {
	mu          sync.RWMutex
	subscribers map[uint64]*subscriber
	nextID      uint64
	closed      bool
	done        chan struct{}
}

type subscriber struct {
	ch     chan Event
	closed bool
}

// NewHub creates the event hub.
func NewHub() *Hub {
	return &Hub{
		subscribers: map[uint64]*subscriber{},
		done:        make(chan struct{}),
	}
}

// Publish delivers the event to every subscriber (non-blocking; the
// timestamp is stamped here so all clients see the same value). Sends
// happen under the read lock so Unsubscribe cannot close a channel
// while it is being sent to.
func (h *Hub) Publish(event Event) {
	event.Time = time.Now().UTC()
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.closed {
		return
	}
	for _, sub := range h.subscribers {
		select {
		case sub.ch <- event:
		default:
			// Buffer full: drop instead of blocking the publisher.
		}
	}
}

// Subscribe registers a new subscriber and returns its id plus the
// event channel (buffered, 32 events).
func (h *Hub) Subscribe() (uint64, <-chan Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nextID++
	sub := &subscriber{ch: make(chan Event, 32)}
	h.subscribers[h.nextID] = sub
	return h.nextID, sub.ch
}

// Unsubscribe removes a subscriber and closes its channel.
func (h *Hub) Unsubscribe(id uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if sub, ok := h.subscribers[id]; ok {
		sub.closed = true
		close(sub.ch)
		delete(h.subscribers, id)
	}
}

// Close terminates the hub; subscriber channels are closed.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	close(h.done)
	for id, sub := range h.subscribers {
		if !sub.closed {
			close(sub.ch)
		}
		delete(h.subscribers, id)
	}
}
