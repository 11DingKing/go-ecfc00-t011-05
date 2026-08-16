package notify

import (
	"sync"
	"time"
)

type Message struct {
	To     string    `json:"to"`
	Body   string    `json:"body"`
	SentAt time.Time `json:"sent_at"`
}

type Notifier interface {
	Send(to, body string) error
	Messages() []Message
}

type InMemoryNotifier struct {
	mu       sync.Mutex
	messages []Message
}

func NewInMemory() *InMemoryNotifier {
	return &InMemoryNotifier{}
}

func (n *InMemoryNotifier) Send(to, body string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.messages = append(n.messages, Message{
		To:     to,
		Body:   body,
		SentAt: time.Now(),
	})
	return nil
}

func (n *InMemoryNotifier) Messages() []Message {
	n.mu.Lock()
	defer n.mu.Unlock()
	result := make([]Message, len(n.messages))
	copy(result, n.messages)
	return result
}

func (n *InMemoryNotifier) Reset() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.messages = nil
}
