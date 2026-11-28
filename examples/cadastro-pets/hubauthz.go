package main

// A small client of the Hub's internal API: authorization (docs/authz-api.md)
// and notifications (docs/notifications.md). Any system can do the same in its
// own language: a few JSON calls over HTTP.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/alanyoshida/hub_portal/internal/identity"
)

type hubAuthz struct {
	base       string // HUB_AUTHZ_URL
	credential string // HUB_RUNTIME_CREDENTIAL
	hc         *http.Client
}

func newHubAuthz(base, credential string) *hubAuthz {
	return &hubAuthz{base: base, credential: credential, hc: &http.Client{Timeout: 5 * time.Second}}
}

type object struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type subject struct {
	Type     string `json:"type"`
	ID       string `json:"id"`
	Relation string `json:"relation,omitempty"`
}

type relation struct {
	Object   object  `json:"object"`
	Relation string  `json:"relation"`
	Subject  subject `json:"subject"`
}

// errAuthz means the Hub did not give an answer; callers deny the action.
var errAuthz = errors.New("autorização do Hub indisponível")

// notify sends a notification to the people, by the sub of their tokens.
// Link, when given, stays under the system's route.
func (c *hubAuthz) notify(ctx context.Context, subjects []string, title, body, link string) error {
	var out map[string]any
	payload := map[string]any{"title": title, "body": body, "link": link, "audience": "people", "subjects": subjects}
	return c.post(ctx, "/_hub/notifications", payload, &out, "Authorization", "Bearer "+c.credential)
}

func (c *hubAuthz) post(ctx context.Context, path string, body, out any, header, value string) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(header, value)
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", errAuthz, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("%w: %s %d: %s", errAuthz, path, resp.StatusCode, data)
	}
	return json.Unmarshal(data, out)
}

// can asks whether the person behind token has relation on the object. fresh
// skips the Hub's short cache, for sensitive actions.
func (c *hubAuthz) can(ctx context.Context, token, rel string, obj object, fresh bool) (bool, error) {
	var out struct {
		Results []struct {
			Allowed bool `json:"allowed"`
		} `json:"results"`
	}
	body := map[string]any{"fresh": fresh, "checks": []map[string]any{{"relation": rel, "object": obj}}}
	if err := c.post(ctx, "/_hub/authz/check", body, &out, identity.Header, token); err != nil {
		return false, err
	}
	if len(out.Results) != 1 {
		return false, errAuthz
	}
	return out.Results[0].Allowed, nil
}

// list returns the ids of objects of typ on which the person has rel.
func (c *hubAuthz) list(ctx context.Context, token, typ, rel string) ([]string, error) {
	var out struct {
		Objects []string `json:"objects"`
	}
	err := c.post(ctx, "/_hub/authz/list-objects", map[string]any{"type": typ, "relation": rel}, &out, identity.Header, token)
	return out.Objects, err
}

// write records and removes relations with the system's runtime credential.
func (c *hubAuthz) write(ctx context.Context, writes, deletes []relation) error {
	var out map[string]int
	body := map[string]any{"writes": writes, "deletes": deletes}
	return c.post(ctx, "/_hub/authz/write", body, &out, "Authorization", "Bearer "+c.credential)
}
