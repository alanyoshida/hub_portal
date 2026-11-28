// Package authz talks to OpenFGA over its HTTP API. The Hub only needs a few
// calls: stores, models, tuples and batch checks.
package authz

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	openfgav1 "github.com/openfga/api/proto/openfga/v1"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/alanyoshida/hub_portal/internal/config"
)

// Tuple is a relationship: user has relation on object.
type Tuple struct {
	User     string `json:"user"`
	Relation string `json:"relation"`
	Object   string `json:"object"`
}

type Client struct {
	base  string
	token string
	hc    *http.Client
}

func New(cfg config.OpenFGA, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{base: cfg.URL, token: cfg.Token, hc: hc}
}

// Error is a non-success answer from OpenFGA.
type Error struct {
	Status  int
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("openfga: status %d: %s %s", e.Status, e.Code, e.Message)
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		var raw []byte
		if m, ok := in.(json.RawMessage); ok {
			raw = m
		} else {
			var err error
			if raw, err = json.Marshal(in); err != nil {
				return err
			}
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("openfga: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode/100 != 2 {
		e := &Error{Status: resp.StatusCode}
		_ = json.Unmarshal(data, e)
		return e
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *Client) CreateStore(ctx context.Context, name string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := c.do(ctx, http.MethodPost, "/stores", map[string]string{"name": name}, &out)
	return out.ID, err
}

func (c *Client) DeleteStore(ctx context.Context, store string) error {
	return c.do(ctx, http.MethodDelete, "/stores/"+store, nil, nil)
}

// WriteModel stores a new authorization model and returns its id. The store
// always evaluates against its most recent model.
func (c *Client) WriteModel(ctx context.Context, store string, model *openfgav1.AuthorizationModel) (string, error) {
	raw, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(&openfgav1.WriteAuthorizationModelRequest{
		SchemaVersion:   model.GetSchemaVersion(),
		TypeDefinitions: model.GetTypeDefinitions(),
		Conditions:      model.GetConditions(),
	})
	if err != nil {
		return "", err
	}
	var out struct {
		ID string `json:"authorization_model_id"`
	}
	err = c.do(ctx, http.MethodPost, "/stores/"+store+"/authorization-models", json.RawMessage(raw), &out)
	return out.ID, err
}

// maxTuplesPerWrite is OpenFGA's limit on writes plus deletes in one request.
const maxTuplesPerWrite = 100

// Write adds and removes tuples. Writing a tuple that exists or deleting one
// that does not is not an error, so the same call can be repeated safely.
// More than 100 changes are sent in several requests, which OpenFGA does not
// apply atomically.
func (c *Client) Write(ctx context.Context, store string, writes, deletes []Tuple) error {
	for len(writes) > 0 || len(deletes) > 0 {
		n := min(len(deletes), maxTuplesPerWrite)
		d := deletes[:n]
		deletes = deletes[n:]
		m := min(len(writes), maxTuplesPerWrite-n)
		w := writes[:m]
		writes = writes[m:]

		body := map[string]any{}
		if len(w) > 0 {
			body["writes"] = map[string]any{"tuple_keys": w, "on_duplicate": "ignore"}
		}
		if len(d) > 0 {
			body["deletes"] = map[string]any{"tuple_keys": d, "on_missing": "ignore"}
		}
		if err := c.do(ctx, http.MethodPost, "/stores/"+store+"/write", body, nil); err != nil {
			return err
		}
	}
	return nil
}

// Read lists every tuple in the store.
func (c *Client) Read(ctx context.Context, store string) ([]Tuple, error) {
	var (
		all   []Tuple
		token string
	)
	for {
		body := map[string]any{"page_size": 100}
		if token != "" {
			body["continuation_token"] = token
		}
		var out struct {
			Tuples []struct {
				Key Tuple `json:"key"`
			} `json:"tuples"`
			ContinuationToken string `json:"continuation_token"`
		}
		if err := c.do(ctx, http.MethodPost, "/stores/"+store+"/read", body, &out); err != nil {
			return nil, err
		}
		for _, t := range out.Tuples {
			all = append(all, t.Key)
		}
		if out.ContinuationToken == "" {
			return all, nil
		}
		token = out.ContinuationToken
	}
}

// maxChecksPerBatch matches OpenFGA's default limit for one batch-check call.
const maxChecksPerBatch = 50

// BatchCheck asks whether user has each relation on object, with the given
// contextual tuples added to every check. The result maps relation to allowed.
// It always reads the latest data: the gateway caches entry decisions itself,
// and OpenFGA's own cache on top would stretch how long a revoked role lasts.
func (c *Client) BatchCheck(ctx context.Context, store, user, object string, relations []string, contextual []Tuple) (map[string]bool, error) {
	result := make(map[string]bool, len(relations))
	for start := 0; start < len(relations); start += maxChecksPerBatch {
		chunk := relations[start:min(start+maxChecksPerBatch, len(relations))]
		checks := make([]map[string]any, 0, len(chunk))
		for i, rel := range chunk {
			item := map[string]any{
				"tuple_key":      Tuple{User: user, Relation: rel, Object: object},
				"correlation_id": strconv.Itoa(start + i),
			}
			if len(contextual) > 0 {
				item["contextual_tuples"] = map[string]any{"tuple_keys": contextual}
			}
			checks = append(checks, item)
		}
		var out struct {
			Result map[string]struct {
				Allowed bool `json:"allowed"`
				Error   *struct {
					Message string `json:"message"`
				} `json:"error"`
			} `json:"result"`
		}
		if err := c.do(ctx, http.MethodPost, "/stores/"+store+"/batch-check", map[string]any{"checks": checks, "consistency": consistency(true)}, &out); err != nil {
			return nil, err
		}
		for i, rel := range chunk {
			r, ok := out.Result[strconv.Itoa(start+i)]
			if !ok {
				return nil, fmt.Errorf("openfga: batch-check sem resultado para %s", rel)
			}
			if r.Error != nil {
				return nil, fmt.Errorf("openfga: batch-check de %s: %s", rel, r.Error.Message)
			}
			result[rel] = r.Allowed
		}
	}
	return result, nil
}

// Consistency of a read: the default lets OpenFGA answer from its cache, the
// higher one skips it and reads the latest data.
func consistency(fresh bool) string {
	if fresh {
		return "HIGHER_CONSISTENCY"
	}
	return "MINIMIZE_LATENCY"
}

// CheckError is OpenFGA refusing one check of a batch, usually because the
// type or relation does not exist in the model.
type CheckError struct {
	Index   int
	Message string
}

func (e *CheckError) Error() string { return fmt.Sprintf("checagem %d: %s", e.Index, e.Message) }

// Check answers each tuple (user has relation on object) in order, with the
// contextual tuples added to every check.
func (c *Client) Check(ctx context.Context, store string, checks []Tuple, contextual []Tuple, fresh bool) ([]bool, error) {
	out := make([]bool, len(checks))
	for start := 0; start < len(checks); start += maxChecksPerBatch {
		chunk := checks[start:min(start+maxChecksPerBatch, len(checks))]
		items := make([]map[string]any, 0, len(chunk))
		for i, t := range chunk {
			item := map[string]any{"tuple_key": t, "correlation_id": strconv.Itoa(start + i)}
			if len(contextual) > 0 {
				item["contextual_tuples"] = map[string]any{"tuple_keys": contextual}
			}
			items = append(items, item)
		}
		var res struct {
			Result map[string]struct {
				Allowed bool `json:"allowed"`
				Error   *struct {
					Message string `json:"message"`
				} `json:"error"`
			} `json:"result"`
		}
		body := map[string]any{"checks": items, "consistency": consistency(fresh)}
		if err := c.do(ctx, http.MethodPost, "/stores/"+store+"/batch-check", body, &res); err != nil {
			return nil, err
		}
		for i := range chunk {
			r, ok := res.Result[strconv.Itoa(start+i)]
			if !ok {
				return nil, fmt.Errorf("openfga: batch-check sem resultado para o item %d", start+i)
			}
			if r.Error != nil {
				return nil, &CheckError{Index: start + i, Message: r.Error.Message}
			}
			out[start+i] = r.Allowed
		}
	}
	return out, nil
}

// ListObjects returns the objects of type typ on which user has relation, as
// full "type:id" strings.
func (c *Client) ListObjects(ctx context.Context, store, user, relation, typ string, contextual []Tuple, fresh bool) ([]string, error) {
	body := map[string]any{"type": typ, "relation": relation, "user": user, "consistency": consistency(fresh)}
	if len(contextual) > 0 {
		body["contextual_tuples"] = map[string]any{"tuple_keys": contextual}
	}
	var res struct {
		Objects []string `json:"objects"`
	}
	if err := c.do(ctx, http.MethodPost, "/stores/"+store+"/list-objects", body, &res); err != nil {
		return nil, err
	}
	return res.Objects, nil
}
