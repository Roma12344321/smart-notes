package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/IBM/sarama"
)

type rawHandler func(ctx context.Context, msg *sarama.ConsumerMessage) error

type Handler[T any] interface {
	Handle(ctx context.Context, msg T) error
}

type Router struct {
	routes map[string]rawHandler
}

func NewRouter() *Router {
	return &Router{
		routes: make(map[string]rawHandler),
	}
}

func Register[T any](router *Router, topic string, handler Handler[T], eventType ...string) {
	key := topic
	if len(eventType) > 0 && eventType[0] != "" {
		key = topic + "#" + eventType[0]
	}

	router.routes[key] = func(ctx context.Context, raw *sarama.ConsumerMessage) error {
		var payload T
		if err := json.Unmarshal(raw.Value, &payload); err != nil {
			return fmt.Errorf("decode %T: %w", payload, err)
		}

		return handler.Handle(ctx, payload)
	}
}

func (r *Router) Dispatch(ctx context.Context, msg *sarama.ConsumerMessage, eventType string) error {
	if eventType != "" {
		if h, ok := r.routes[msg.Topic+"#"+eventType]; ok {
			return h(ctx, msg)
		}
	}

	if h, ok := r.routes[msg.Topic]; ok {
		return h(ctx, msg)
	}

	return nil
}

func (r *Router) Topics() []string {
	unique := make(map[string]struct{})
	for k := range r.routes {
		topic, _, _ := strings.Cut(k, "#")
		unique[topic] = struct{}{}
	}

	res := make([]string, 0, len(unique))
	for t := range unique {
		res = append(res, t)
	}

	return res
}
