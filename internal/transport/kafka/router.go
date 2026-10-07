package kafka

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/IBM/sarama"
)

type Handler[T any] interface {
	Handle(ctx context.Context, msg *T) error
}

type rawHandler func(ctx context.Context, msg *sarama.ConsumerMessage) error

type Router struct {
	topicHandlers map[string]rawHandler
	eventHandlers map[string]map[string]rawHandler
}

func NewRouter() *Router {
	return &Router{
		topicHandlers: make(map[string]rawHandler),
		eventHandlers: make(map[string]map[string]rawHandler),
	}
}

type Route[T any] struct {
	router    *Router
	topic     string
	eventType string
}

func RouteTopic[T any](r *Router, topic string) *Route[T] {
	return &Route[T]{router: r, topic: topic}
}

func RouteEvent[T any](r *Router, topic, eventType string) *Route[T] {
	return &Route[T]{router: r, topic: topic, eventType: eventType}
}

func (r *Route[T]) Handle(h Handler[T]) {
	r.handleFunc(h.Handle)
}

func (r *Route[T]) handleFunc(fn func(ctx context.Context, msg *T) error) {
	wrapper := func(ctx context.Context, msg *sarama.ConsumerMessage) error {
		var payload T
		if err := json.Unmarshal(msg.Value, &payload); err != nil {
			return fmt.Errorf("failed to unmarshal JSON into %T: %w", payload, err)
		}
		return fn(ctx, &payload)
	}

	if r.eventType != "" {
		if _, ok := r.router.eventHandlers[r.topic]; !ok {
			r.router.eventHandlers[r.topic] = make(map[string]rawHandler)
		}
		r.router.eventHandlers[r.topic][r.eventType] = wrapper
	} else {
		r.router.topicHandlers[r.topic] = wrapper
	}
}

func (r *Router) Dispatch(ctx context.Context, msg *sarama.ConsumerMessage, eventType string) error {
	if eventType != "" {
		if events, ok := r.eventHandlers[msg.Topic]; ok {
			if handler, ok := events[eventType]; ok {
				return handler(ctx, msg)
			}
		}
	}

	if handler, ok := r.topicHandlers[msg.Topic]; ok {
		return handler(ctx, msg)
	}

	return nil
}
