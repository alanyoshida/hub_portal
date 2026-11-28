package identity

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func newSigner(t *testing.T) *Signer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func serveJWKS(t *testing.T, s *Signer) *Verifier {
	t.Helper()
	srv := httptest.NewServer(s.JWKSHandler())
	t.Cleanup(srv.Close)
	return NewVerifier(srv.URL, srv.Client())
}

var ana = Claims{Subject: "sub-ana", Name: "Ana Admin", Groups: []string{"hub-admins"}}

func TestKeyFileRoundTrip(t *testing.T) {
	data, err := GenerateKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "chave.pem")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSigner(path)
	if err != nil {
		t.Fatalf("carregar chave gerada: %v", err)
	}
	if s.public.KeyID == "" {
		t.Fatal("chave sem kid")
	}
	if _, err := LoadSigner(filepath.Join(t.TempDir(), "inexistente.pem")); err == nil {
		t.Fatal("deveria falhar com arquivo inexistente")
	}
}

func TestJWKSPublishesOnlyThePublicKey(t *testing.T) {
	s := newSigner(t)
	rec := httptest.NewRecorder()
	s.JWKSHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	var set jose.JSONWebKeySet
	if err := json.Unmarshal(rec.Body.Bytes(), &set); err != nil {
		t.Fatalf("conjunto de chaves inválido: %v", err)
	}
	if len(set.Keys) != 1 || !set.Keys[0].IsPublic() || set.Keys[0].KeyID != s.public.KeyID || set.Keys[0].Algorithm != "ES256" {
		t.Fatalf("conjunto de chaves inesperado: %+v", set.Keys)
	}
	if strings.Contains(rec.Body.String(), `"d"`) {
		t.Fatal("a parte privada da chave não pode ser publicada")
	}
}

func TestIssuedTokenContent(t *testing.T) {
	s := newSigner(t)
	raw, err := s.Issue(ana, "hub-admin")
	if err != nil {
		t.Fatal(err)
	}
	got, err := serveJWKS(t, s).Verify(context.Background(), raw, "hub-admin")
	if err != nil {
		t.Fatalf("token emitido deveria ser válido: %v", err)
	}
	if got.Subject != "sub-ana" || got.Name != "Ana Admin" || !slices.Equal(got.Groups, []string{"hub-admins"}) {
		t.Errorf("conteúdo = %+v", got)
	}
	if d := time.Until(got.Expiry); d <= 0 || d > TTL {
		t.Errorf("validade deveria ser curta, restam %s", d)
	}

	tok, _ := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.ES256})
	var c map[string]any
	_ = tok.UnsafeClaimsWithoutVerification(&c)
	for _, k := range []string{"iss", "aud", "sub", "name", "groups", "iat", "exp", "jti"} {
		if _, ok := c[k]; !ok {
			t.Errorf("claim %s ausente", k)
		}
	}
}

func TestEmptyGroupsAreAnEmptyList(t *testing.T) {
	s := newSigner(t)
	raw, _ := s.Issue(Claims{Subject: "x"}, "hub-admin")
	tok, _ := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.ES256})
	var c map[string]any
	_ = tok.UnsafeClaimsWithoutVerification(&c)
	if g, ok := c["groups"].([]any); !ok || len(g) != 0 {
		t.Fatalf("groups deveria ser lista vazia, veio %#v", c["groups"])
	}
}

func TestVerifyRejects(t *testing.T) {
	s := newSigner(t)
	v := serveJWKS(t, s)
	valid, _ := s.Issue(ana, "hub-admin")

	expired, _ := s.IssueAt(ana, "hub-admin", time.Now().Add(-2*TTL))
	otherAudience, _ := s.Issue(ana, "cadastro-pets")
	otherKey, _ := newSigner(t).Issue(ana, "hub-admin")

	parts := strings.Split(valid, ".")
	payload := []byte(`{"iss":"hub","aud":["hub-admin"],"sub":"sub-mallory","exp":9999999999}`)
	tampered := parts[0] + "." + b64(payload) + "." + parts[2]
	unsigned := b64([]byte(`{"alg":"none","typ":"JWT"}`)) + "." + b64(payload) + "."

	cases := map[string]string{
		"vazio":                    "",
		"lixo":                     "nao-e-um-token",
		"expirado":                 expired,
		"outro destino":            otherAudience,
		"adulterado":               tampered,
		"assinado por outra chave": otherKey,
		"sem assinatura":           unsigned,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := v.Verify(context.Background(), raw, "hub-admin"); err != ErrInvalidToken {
				t.Fatalf("esperava ErrInvalidToken, veio %v", err)
			}
		})
	}
}

func TestVerifierReportsUnreachableKeys(t *testing.T) {
	s := newSigner(t)
	raw, _ := s.Issue(ana, "hub-admin")
	v := NewVerifier("http://127.0.0.1:1/jwks", &http.Client{Timeout: time.Second})
	_, err := v.Verify(context.Background(), raw, "hub-admin")
	if err == nil || err == ErrInvalidToken {
		t.Fatalf("chaves inacessíveis devem gerar erro distinto de token inválido, veio %v", err)
	}
}

func TestPermissionsClaim(t *testing.T) {
	s := newSigner(t)
	v := serveJWKS(t, s)
	parse := func(raw string) map[string]any {
		tok, _ := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.ES256})
		var c map[string]any
		_ = tok.UnsafeClaimsWithoutVerification(&c)
		return c
	}

	noPerms, _ := s.Issue(ana, "hub-admin")
	if _, ok := parse(noPerms)["permissions"]; ok {
		t.Fatal("tokens dos serviços do Hub não levam permissions")
	}

	withNone := ana
	withNone.Permissions = []string{}
	raw, _ := s.Issue(withNone, "cadastro-pets")
	if p, ok := parse(raw)["permissions"].([]any); !ok || len(p) != 0 {
		t.Fatalf("sistema sem permissões recebe lista vazia, veio %#v", parse(raw)["permissions"])
	}

	with := ana
	with.Permissions = []string{"pets_criar", "pets_ler"}
	raw, _ = s.Issue(with, "cadastro-pets")
	got, err := v.Verify(context.Background(), raw, "cadastro-pets")
	if err != nil || !slices.Equal(got.Permissions, []string{"pets_criar", "pets_ler"}) {
		t.Fatalf("permissões verificadas = %v (%v)", got.Permissions, err)
	}
}

func TestVerifyAnyReportsTheAudience(t *testing.T) {
	s := newSigner(t)
	v := s.Verifier()
	raw, _ := s.Issue(Claims{Subject: "sub-carla", Groups: []string{"veterinarios"}, Permissions: []string{"pets_ler"}}, "cadastro-pets")
	c, err := v.VerifyAny(context.Background(), raw)
	if err != nil || c.Audience != "cadastro-pets" || c.Subject != "sub-carla" || !slices.Equal(c.Permissions, []string{"pets_ler"}) {
		t.Fatalf("VerifyAny = %+v %v", c, err)
	}

	expired, _ := s.IssueAt(ana, "cadastro-pets", time.Now().Add(-2*TTL))
	otherKey, _ := newSigner(t).Issue(ana, "cadastro-pets")
	for name, raw := range map[string]string{"vazio": "", "expirado": expired, "outra chave": otherKey} {
		if _, err := v.VerifyAny(context.Background(), raw); err != ErrInvalidToken {
			t.Errorf("%s: esperava ErrInvalidToken, veio %v", name, err)
		}
	}
}
