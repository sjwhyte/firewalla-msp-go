package firewalla

import (
	"context"
	"iter"
	"net/url"
	"strconv"
)

// Flow is one network flow, or a blocked flow when Block is true.
//
// Status, Box, Domain, SPort, DPort, and Total are not part of the documented
// response model and may be empty; prefer Block, GID, and Destination.
type Flow struct {
	TS          Timestamp    `json:"ts"` // time the flow ended
	GID         string       `json:"gid"`
	Protocol    string       `json:"protocol,omitempty"`
	Direction   string       `json:"direction"`
	Block       bool         `json:"block"`
	BlockType   string       `json:"blockType,omitempty"` // "ip" or "dns"; blocked flows only
	Download    int64        `json:"download"`
	Upload      int64        `json:"upload"`
	Duration    float64      `json:"duration,omitempty"` // seconds
	Count       int          `json:"count"`              // connections, sessions, or blocks
	Device      *FlowDevice  `json:"device,omitempty"`
	Source      *FlowHost    `json:"source,omitempty"`
	Destination *FlowHost    `json:"destination,omitempty"`
	Region      string       `json:"region,omitempty"`
	Category    string       `json:"category,omitempty"`
	Network     *NetworkRef  `json:"network,omitempty"`
	Group       *DeviceGroup `json:"group,omitempty"`

	Status string      `json:"status"`
	Box    *FlowBoxRef `json:"box,omitempty"`
	Domain string      `json:"domain,omitempty"`
	SPort  int         `json:"sport"`
	DPort  int         `json:"dport"`
	Total  int64       `json:"total"`
}

// FlowDevice is the monitored device involved in a flow.
type FlowDevice struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	IP   string   `json:"ip,omitempty"`
	Port FlowPort `json:"port,omitempty"`
}

// FlowPort is a port number that the API returns as a JSON string. A JSON
// number is accepted too.
type FlowPort string

func (p *FlowPort) UnmarshalJSON(data []byte) error {
	var s string
	if err := unmarshalFlexibleString(&s, data); err != nil {
		return err
	}
	*p = FlowPort(s)
	return nil
}

// FlowHost is one end of a flow. For a local device, ID and Name are the
// device's; otherwise they are the remote domain or IP.
type FlowHost struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	IP   string `json:"ip"`
}

type FlowBoxRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type FlowListOptions struct {
	Query   string
	GroupBy string
	SortBy  string
	Limit   int
	Cursor  string
}

func flowListQuery(opts *FlowListOptions) url.Values {
	q := url.Values{}
	if opts == nil {
		return q
	}
	if opts.Query != "" {
		q.Set("query", opts.Query)
	}
	if opts.GroupBy != "" {
		q.Set("groupBy", opts.GroupBy)
	}
	if opts.SortBy != "" {
		q.Set("sortBy", opts.SortBy)
	}
	if opts.Limit > 0 {
		q.Set("limit", strconv.Itoa(opts.Limit))
	}
	if opts.Cursor != "" {
		q.Set("cursor", opts.Cursor)
	}
	return q
}

func (s *FlowsService) List(ctx context.Context, opts *FlowListOptions) (*Page[Flow], error) {
	var out Page[Flow]
	if err := s.client.do(ctx, "GET", "/flows", flowListQuery(opts), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *FlowsService) All(ctx context.Context, opts *FlowListOptions) iter.Seq2[Flow, error] {
	return paginate(ctx, func(cursor string) (*Page[Flow], error) {
		o := FlowListOptions{}
		if opts != nil {
			o = *opts
		}
		o.Cursor = cursor
		return s.List(ctx, &o)
	})
}
