// Package identity issues and checks the short-lived token the gateway attaches
// to every request it forwards. Services behind the gateway trust a person's
// identity only through this token.
package identity

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	// Header carries the token on forwarded requests.
	Header = "X-Hub-Identity"
	Issuer = "hub"
	TTL    = 60 * time.Second
	// leeway absorbs small clock differences between gateway and services.
	leeway = 5 * time.Second
)

type Claims struct {
	Subject string   `json:"sub"`
	Name    string   `json:"name"`
	Groups  []string `json:"groups"`
	// Permissions are the person's general permissions in the destination
	// system. Nil means the token carries no permissions claim at all, as for
	// the Hub's own services; a system always gets a list, maybe empty.
	Permissions []string  `json:"permissions,omitempty"`
	Audience    string    `json:"-"`
	Expiry      time.Time `json:"-"`
}

type tokenClaims struct {
	jwt.Claims
	Name        string    `json:"name"`
	Groups      []string  `json:"groups"`
	Permissions *[]string `json:"permissions,omitempty"`
}

// GenerateKeyPEM creates a new P-256 signing key encoded as PKCS#8 PEM.
func GenerateKeyPEM() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

type Signer struct {
	signer jose.Signer
	public jose.JSONWebKey
}

func LoadSigner(path string) (*Signer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ler chave de assinatura: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("chave de assinatura em %s não está em formato PEM", path)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("chave de assinatura em %s: %w", path, err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, fmt.Errorf("chave de assinatura em %s deve ser ECDSA P-256", path)
	}
	return NewSigner(key)
}

func NewSigner(key *ecdsa.PrivateKey) (*Signer, error) {
	pub := jose.JSONWebKey{Key: &key.PublicKey, Algorithm: string(jose.ES256), Use: "sig"}
	thumb, err := pub.Thumbprint(crypto.SHA256)
	if err != nil {
		return nil, err
	}
	pub.KeyID = base64.RawURLEncoding.EncodeToString(thumb)
	s, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", pub.KeyID))
	if err != nil {
		return nil, err
	}
	return &Signer{signer: s, public: pub}, nil
}

// Issue signs a token for the person, valid only for the given audience.
func (s *Signer) Issue(c Claims, audience string) (string, error) {
	return s.IssueAt(c, audience, time.Now())
}

// IssueAt signs a token as if issued at now; tests use it to produce expired tokens.
func (s *Signer) IssueAt(c Claims, audience string, now time.Time) (string, error) {
	jti := make([]byte, 12)
	_, _ = rand.Read(jti)
	groups := c.Groups
	if groups == nil {
		groups = []string{}
	}
	return jwt.Signed(s.signer).Claims(tokenClaims{
		Claims: jwt.Claims{
			Issuer:    Issuer,
			Subject:   c.Subject,
			Audience:  jwt.Audience{audience},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Expiry:    jwt.NewNumericDate(now.Add(TTL)),
			ID:        base64.RawURLEncoding.EncodeToString(jti),
		},
		Name:        c.Name,
		Groups:      groups,
		Permissions: permissionsClaim(c.Permissions),
	}).Serialize()
}

func permissionsClaim(p []string) *[]string {
	if p == nil {
		return nil
	}
	cp := append([]string{}, p...)
	return &cp
}

// JWKSHandler publishes the public key services use to check tokens.
func (s *Signer) JWKSHandler() http.Handler {
	body, _ := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{s.public}})
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/jwk-set+json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(body)
	})
}

var ErrInvalidToken = errors.New("token de identidade inválido")

// Verifier checks tokens against the gateway's published keys, fetching them
// lazily and again when a token names a key it has not seen.
type Verifier struct {
	jwksURL string
	client  *http.Client

	mu        sync.Mutex
	keys      jose.JSONWebKeySet
	fetchedAt time.Time
}

// minRefetch limits how often unknown key IDs can make the verifier fetch the
// key set again.
const minRefetch = 10 * time.Second

// Verifier returns a verifier that knows this signer's key without fetching
// it, for services that issue and check tokens in the same process.
func (s *Signer) Verifier() *Verifier {
	return &Verifier{keys: jose.JSONWebKeySet{Keys: []jose.JSONWebKey{s.public}}, fetchedAt: time.Now()}
}

func NewVerifier(jwksURL string, client *http.Client) *Verifier {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &Verifier{jwksURL: jwksURL, client: client}
}

func (v *Verifier) Verify(ctx context.Context, raw, audience string) (Claims, error) {
	return v.verify(ctx, raw, audience)
}

// VerifyAny checks a token issued for any single audience and reports which
// one in Claims.Audience. The authorization API uses it: the audience names
// the system the person is in.
func (v *Verifier) VerifyAny(ctx context.Context, raw string) (Claims, error) {
	return v.verify(ctx, raw, "")
}

func (v *Verifier) verify(ctx context.Context, raw, audience string) (Claims, error) {
	tok, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil || len(tok.Headers) != 1 {
		return Claims{}, ErrInvalidToken
	}
	key, err := v.key(ctx, tok.Headers[0].KeyID)
	if err != nil {
		return Claims{}, err
	}
	var c tokenClaims
	if err := tok.Claims(key.Key, &c); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if audience == "" {
		if len(c.Audience) != 1 || c.Audience[0] == "" {
			return Claims{}, ErrInvalidToken
		}
		audience = c.Audience[0]
	}
	if err := c.Claims.ValidateWithLeeway(jwt.Expected{
		Issuer:      Issuer,
		AnyAudience: jwt.Audience{audience},
		Time:        time.Now(),
	}, leeway); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if c.Subject == "" || c.Expiry == nil {
		return Claims{}, ErrInvalidToken
	}
	out := Claims{Subject: c.Subject, Name: c.Name, Groups: c.Groups, Audience: audience, Expiry: c.Expiry.Time()}
	if c.Permissions != nil {
		out.Permissions = *c.Permissions
	}
	return out, nil
}

func (v *Verifier) key(ctx context.Context, kid string) (*jose.JSONWebKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if k := v.keys.Key(kid); len(k) == 1 {
		return &k[0], nil
	}
	if !v.fetchedAt.IsZero() && time.Since(v.fetchedAt) < minRefetch {
		return nil, ErrInvalidToken
	}
	if err := v.fetch(ctx); err != nil {
		return nil, err
	}
	if k := v.keys.Key(kid); len(k) == 1 {
		return &k[0], nil
	}
	return nil, ErrInvalidToken
}

func (v *Verifier) fetch(ctx context.Context) error {
	if v.jwksURL == "" {
		return ErrInvalidToken
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return err
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return fmt.Errorf("buscar chaves do gateway: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("buscar chaves do gateway: status %d", resp.StatusCode)
	}
	var set jose.JSONWebKeySet
	if err := json.NewDecoder(resp.Body).Decode(&set); err != nil {
		return fmt.Errorf("chaves do gateway em formato inválido: %w", err)
	}
	v.keys, v.fetchedAt = set, time.Now()
	return nil
}
