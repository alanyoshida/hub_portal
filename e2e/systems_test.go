//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

type demoSystem struct {
	Name, Route, Address, Description string
	Permissions                       []string
}

// register issues a key, registers the system with it and publishes a model
// with the given permissions, as a pipeline would. It returns the system id.
func register(t *testing.T, admin *browser, s demoSystem) string {
	t.Helper()
	code, out := admin.send(http.MethodPost, "/api/admin/registration-keys", map[string]string{"name": "pipeline-" + s.Route})
	if code != http.StatusCreated {
		t.Fatalf("emitir chave: %d %s", code, out)
	}
	var key struct {
		Value string `json:"value"`
	}
	json.Unmarshal(out, &key)
	put := func(path string, v any) []byte {
		body, _ := json.Marshal(v)
		req, _ := http.NewRequest(http.MethodPut, hubURL()+path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key.Value)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		out := readAll(resp)
		if resp.StatusCode >= 300 {
			t.Fatalf("PUT %s: %d %s", path, resp.StatusCode, out)
		}
		return []byte(out)
	}
	var sys struct {
		ID string `json:"id"`
	}
	json.Unmarshal(put("/api/registration/system", map[string]string{
		"name": s.Name, "route": s.Route, "internal_address": s.Address, "description": s.Description,
	}), &sys)
	if len(s.Permissions) > 0 {
		module := "module " + s.Route + "\n\nextend type system\n  relations\n"
		for _, p := range s.Permissions {
			module += "    define " + p + ": [role#assignee]\n"
		}
		put("/api/registration/system/permissions", map[string]string{"module": module})
	}
	return sys.ID
}

func approve(t *testing.T, admin *browser, id, owner string) {
	t.Helper()
	if code, out := admin.send(http.MethodPost, "/api/admin/systems/"+id+"/approve", map[string]string{"owner_group": owner}); code != http.StatusOK {
		t.Fatalf("aprovar: %d %s", code, out)
	}
}

// role creates a role with its permissions and grants it to a group.
func role(t *testing.T, owner *browser, sysID, name, description string, perms []string, group string) {
	t.Helper()
	code, out := owner.send(http.MethodPost, "/api/systems/"+sysID+"/roles", map[string]string{"name": name, "description": description})
	if code != http.StatusOK {
		t.Fatalf("criar role %s: %d %s", name, code, out)
	}
	var access accessInfo
	json.Unmarshal(out, &access)
	id := ""
	for _, r := range access.Roles {
		if r.Name == name {
			id = r.ID
		}
	}
	base := "/api/systems/" + sysID + "/roles/" + id
	if code, out := owner.send(http.MethodPut, base+"/permissions", map[string]any{"permissions": perms}); code != http.StatusOK {
		t.Fatalf("permissões da role %s: %d %s", name, code, out)
	}
	if code, out := owner.send(http.MethodPost, base+"/grants", map[string]string{"group": group}); code != http.StatusOK {
		t.Fatalf("conceder role %s: %d %s", name, code, out)
	}
}
