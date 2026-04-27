package vector

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/qdrant/go-client/qdrant"
)

type Point struct {
	ID      string
	Vector  []float32
	Payload map[string]any
}

type Hit struct {
	ID      string
	Score   float32
	Payload map[string]any
}

type Client struct {
	c *qdrant.Client
}

func New(host string, port int, apiKey string) (*Client, error) {
	cfg := &qdrant.Config{
		Host: host,
		Port: port,
	}
	if apiKey != "" {
		cfg.APIKey = apiKey
		cfg.UseTLS = true
	}
	c, err := qdrant.NewClient(cfg)
	if err != nil {
		return nil, err
	}
	return &Client{c: c}, nil
}

func (c *Client) Close() error { return c.c.Close() }

// EnsureCollection creates the collection if absent. Cosine distance is the
// industry default for normalized embedding similarity.
func (c *Client) EnsureCollection(ctx context.Context, name string, dim int) error {
	exists, err := c.c.CollectionExists(ctx, name)
	if err != nil {
		return fmt.Errorf("qdrant exists: %w", err)
	}
	if exists {
		return nil
	}
	return c.c.CreateCollection(ctx, &qdrant.CreateCollection{
		CollectionName: name,
		VectorsConfig: qdrant.NewVectorsConfig(&qdrant.VectorParams{
			Size:     uint64(dim),
			Distance: qdrant.Distance_Cosine,
		}),
	})
}

func (c *Client) Upsert(ctx context.Context, collection string, points []Point) error {
	if len(points) == 0 {
		return nil
	}
	qpoints := make([]*qdrant.PointStruct, len(points))
	for i, p := range points {
		id := p.ID
		if id == "" {
			id = uuid.NewString()
		}
		qpoints[i] = &qdrant.PointStruct{
			Id:      qdrant.NewIDUUID(id),
			Vectors: qdrant.NewVectors(p.Vector...),
			Payload: qdrant.NewValueMap(p.Payload),
		}
	}
	wait := true
	_, err := c.c.Upsert(ctx, &qdrant.UpsertPoints{
		CollectionName: collection,
		Wait:           &wait,
		Points:         qpoints,
	})
	if err != nil {
		return fmt.Errorf("qdrant upsert: %w", err)
	}
	return nil
}

func (c *Client) Search(ctx context.Context, collection string, vector []float32, topK int) ([]Hit, error) {
	limit := uint64(topK)
	withPayload := qdrant.NewWithPayload(true)
	resp, err := c.c.Query(ctx, &qdrant.QueryPoints{
		CollectionName: collection,
		Query:          qdrant.NewQuery(vector...),
		Limit:          &limit,
		WithPayload:    withPayload,
	})
	if err != nil {
		return nil, fmt.Errorf("qdrant search: %w", err)
	}
	out := make([]Hit, 0, len(resp))
	for _, p := range resp {
		h := Hit{Score: p.Score}
		if u := p.Id.GetUuid(); u != "" {
			h.ID = u
		} else {
			h.ID = fmt.Sprintf("%d", p.Id.GetNum())
		}
		h.Payload = make(map[string]any, len(p.Payload))
		for k, v := range p.Payload {
			h.Payload[k] = valueToAny(v)
		}
		out = append(out, h)
	}
	return out, nil
}

func valueToAny(v *qdrant.Value) any {
	if v == nil {
		return nil
	}
	switch k := v.Kind.(type) {
	case *qdrant.Value_StringValue:
		return k.StringValue
	case *qdrant.Value_IntegerValue:
		return k.IntegerValue
	case *qdrant.Value_DoubleValue:
		return k.DoubleValue
	case *qdrant.Value_BoolValue:
		return k.BoolValue
	case *qdrant.Value_ListValue:
		out := make([]any, 0, len(k.ListValue.Values))
		for _, x := range k.ListValue.Values {
			out = append(out, valueToAny(x))
		}
		return out
	case *qdrant.Value_StructValue:
		out := make(map[string]any, len(k.StructValue.Fields))
		for f, x := range k.StructValue.Fields {
			out[f] = valueToAny(x)
		}
		return out
	}
	return nil
}
