//go:build e2e

package e2e

import "os"

func keycloakURL() string {
	if v := os.Getenv("HUB_E2E_KEYCLOAK_URL"); v != "" {
		return v
	}
	return "http://localhost:18180"
}
