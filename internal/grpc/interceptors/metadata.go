package interceptors

import (
	"google.golang.org/grpc/metadata"
)

type metadataCarrier struct {
	metadata.MD
}

func NewMetadataCarrier(md metadata.MD) metadataCarrier {
	if md == nil {
		md = metadata.MD{}
	}
	return metadataCarrier{MD: md}
}

func (c metadataCarrier) Get(key string) string {
	vals := c.MD.Get(key)
	if len(vals) == 0 {
		return ""
	}
	return vals[0]
}

func (c metadataCarrier) Set(key, value string) {
	c.MD.Set(key, value)
}

func (c metadataCarrier) Keys() []string {
	keys := make([]string, 0, len(c.MD))
	for k := range c.MD {
		keys = append(keys, k)
	}
	return keys
}

func rpcMethod(info any) string {
	type withFullMethod interface {
		FullMethod() string
	}
	if i, ok := info.(withFullMethod); ok {
		return i.FullMethod()
	}
	return "unknown"
}
