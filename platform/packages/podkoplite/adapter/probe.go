package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/podkop-net/podkop-experimental/src/backend/engine"
	"github.com/podkop-net/podkop-experimental/src/backend/model"
	"github.com/podkop-net/podkop-experimental/src/backend/subscription"
)

// Only tags assigned to the saved list are accepted. Do not expose credentials,
// caller-controlled test URLs, inbound listeners or the router's fwmark.
func nodeTag(i int) string { return fmt.Sprintf("node-%d", i+1) }
func decode(n subscription.Server) (object, error) {
	b, _, e := engine.DecodeLink(n.Link)
	if e != nil {
		return nil, e
	}
	var out object
	if e = json.Unmarshal(b, &out); e != nil || out == nil {
		return nil, errors.New("invalid transport")
	}
	return out, nil
}
func probe(n subscription.Server, target string) (uint16, error) {
	out, e := decode(n)
	if e != nil {
		return 0, e
	}
	out["tag"] = "test"
	b, e := json.Marshal(object{"log": object{"disabled": true}, "outbounds": []object{out}})
	if e != nil {
		return 0, e
	}
	box, e := engine.Build(b)
	if e != nil {
		return 0, e
	}
	defer box.Close(time.Second)
	if e = box.Start(); e != nil {
		return 0, e
	}
	return box.TestOutbound("test", target, 5*time.Second)
}
func (s *session) ping(ctx context.Context, arg string) (any, error) {
	var q struct {
		Tags  []string
		Group string
	}
	if json.Unmarshal([]byte(arg), &q) != nil || !(q.Group == "" && len(q.Tags) == 1 || q.Group != "" && len(q.Tags) == 0) {
		return nil, errors.New("Ожидается один узел")
	}
	nodes, e := parseFeed(ctx, s.saved.Feed)
	if e != nil {
		return nil, e
	}
	if q.Group != "" {
		return s.groupPing(ctx, nodes, q.Group, model.DefaultTestingURLs[0])
	}
	for i, n := range nodes {
		if tag := nodeTag(i); tag == q.Tags[0] && n.Usable() {
			delay, e := probe(n, model.DefaultTestingURLs[0])
			if e != nil {
				return object{"res": object{tag: 0}, "why": object{tag: "Сервер не ответил"}}, nil
			}
			return object{"res": object{tag: delay}}, nil
		}
	}
	return nil, errors.New("Узел отсутствует")
}
