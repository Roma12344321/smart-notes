package kafka

import (
	"github.com/IBM/sarama"
	"go.opentelemetry.io/otel/propagation"
)

type ConsumerMessageCarrier struct {
	msg *sarama.ConsumerMessage
}

var _ propagation.TextMapCarrier = (*ConsumerMessageCarrier)(nil)

func (c ConsumerMessageCarrier) Get(key string) string {
	for _, h := range c.msg.Headers {
		if string(h.Key) == key {
			return string(h.Value)
		}
	}

	return ""
}

func (c ConsumerMessageCarrier) Set(_ string, _ string) {}

func (c ConsumerMessageCarrier) Keys() []string {
	keys := make([]string, len(c.msg.Headers))
	for i, h := range c.msg.Headers {
		keys[i] = string(h.Key)
	}

	return keys
}
