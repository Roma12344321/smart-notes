package kafka

import (
	"fmt"

	"github.com/hamba/avro/v2"
)

type Serializer interface {
	Encode(data any) ([]byte, error)
}

type AvroSerializer struct {
	schema avro.Schema
}

func NewAvroSerializer(schemaJSON string) (*AvroSerializer, error) {
	parsed, err := avro.Parse(schemaJSON)
	if err != nil {
		return nil, fmt.Errorf("failed to parse avro schema: %w", err)
	}

	return &AvroSerializer{schema: parsed}, nil
}

func (s *AvroSerializer) Encode(data any) ([]byte, error) {
	return avro.Marshal(s.schema, data)
}
