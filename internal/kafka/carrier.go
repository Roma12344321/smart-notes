package kafka

import (
	"github.com/IBM/sarama"
	"go.opentelemetry.io/otel/propagation"
)

type RecordHeadersCarrier struct {
	Headers *[]sarama.RecordHeader
}

var _ propagation.TextMapCarrier = (*RecordHeadersCarrier)(nil)

func (c *RecordHeadersCarrier) Get(key string) string {
	if c.Headers == nil {
		return ""
	}

	for _, h := range *c.Headers {
		if string(h.Key) == key {
			return string(h.Value)
		}
	}

	return ""
}

func (c *RecordHeadersCarrier) Set(key string, value string) {
	if c.Headers == nil {
		headers := make([]sarama.RecordHeader, 0, 1)
		c.Headers = &headers
	}

	for i, h := range *c.Headers {
		if string(h.Key) == key {
			(*c.Headers)[i].Value = []byte(value)
			return
		}
	}

	*c.Headers = append(*c.Headers, sarama.RecordHeader{
		Key:   []byte(key),
		Value: []byte(value),
	})
}

func (c *RecordHeadersCarrier) Keys() []string {
	if c.Headers == nil {
		return nil
	}

	keys := make([]string, len(*c.Headers))

	for i, h := range *c.Headers {
		keys[i] = string(h.Key)
	}

	return keys
}
