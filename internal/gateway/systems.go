package gateway

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/alanyoshida/hub_portal/internal/audit"
	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/hubmenu"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

const (
	// decisionTTL keeps access changes effective within the 10 seconds the
	// spec allows.
	decisionTTL = 5 * time.Second
	// maxContextualTuples is OpenFGA's limit per check.
	maxContextualTuples = 100
)

type decision struct {
	access      bool
	permissions []string
	at          time.Time
}

type decisionKey struct {
	session string
	system  string
}

// systemRouter serves the routes of approved systems: it lets in only people
// with some role in the system and forwards their requests with an identity
// token for that system.
type systemRouter struct {
	pool    *pgxpool.Pool
	fga     *authz.Client
	catalog *catalog
	proxy   http.Handler
	// verifier checks the tokens systems send back to the authorization API.
	verifier *identity.Verifier

	mu        sync.Mutex
	decisions map[decisionKey]decision
	swept     time.Time
}

func newSystemRouter(pool *pgxpool.Pool, fga *authz.Client, signer *identity.Signer, hub string) *systemRouter {
	return &systemRouter{
		pool:      pool,
		fga:       fga,
		catalog:   &catalog{pool: pool},
		proxy:     newSystemProxy(signer, hub),
		verifier:  signer.Verifier(),
		decisions: map[decisionKey]decision{},
	}
}

// forwardToSystem sends a request made at the system's origin to the system,
// if the person behind the session still has access to it.
func (g *Gateway) forwardToSystem(w http.ResponseWriter, r *http.Request, e catalogEntry, sess *Session) {
	sr := g.systems
	d, ok := g.allowed(w, r, sess, e)
	if !ok {
		return
	}
	info := forwardInfo{
		target: e.Target,
		claims: identity.Claims{Subject: sess.Subject, Name: sess.Name, Groups: sess.Groups, Permissions: d.permissions},
		route:  e.Route,
		name:   e.Name,
	}
	sr.proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), forwardKey{}, info)))
}

// allowed returns the person's decision for the system, or answers the
// request itself with a Hub page when they may not enter.
func (g *Gateway) allowed(w http.ResponseWriter, r *http.Request, sess *Session, e catalogEntry) (decision, bool) {
	d, err := g.systems.decide(r.Context(), sess, e)
	if err != nil {
		slog.Error("autorizar acesso a sistema", "sistema", e.Route, "erro", err)
		g.page(w, r, http.StatusServiceUnavailable, "Não foi possível verificar seu acesso",
			"O Hub não conseguiu confirmar o seu acesso a "+e.Name+" agora. Tente de novo em instantes.")
		return d, false
	}
	if !d.access {
		g.page(w, r, http.StatusForbidden, "Você não tem acesso a "+e.Name,
			"Seu usuário não recebeu nenhuma role neste sistema. Peça acesso a quem administra "+e.Name+" na sua área.")
		return d, false
	}
	return d, true
}

// decide returns whether the person may enter the system and which general
// permissions they have, from a short cache or from OpenFGA. A fresh decision
// also records the session's first entry or first refusal in the audit log.
func (sr *systemRouter) decide(ctx context.Context, sess *Session, e catalogEntry) (decision, error) {
	key := decisionKey{session: string(sess.idHash), system: e.ID}
	sr.mu.Lock()
	if d, ok := sr.decisions[key]; ok && time.Since(d.at) < decisionTTL {
		sr.mu.Unlock()
		return d, nil
	}
	sr.sweepLocked()
	sr.mu.Unlock()

	d := decision{permissions: []string{}, at: time.Now()}
	if e.Store != "" {
		groups, err := sr.grantedGroups(ctx, e.ID, sess.Groups)
		if err != nil {
			return d, err
		}
		contextual := make([]authz.Tuple, 0, len(groups))
		for _, g := range groups {
			contextual = append(contextual, authz.Membership(sess.Subject, g))
		}
		relations := append([]string{authz.AccessRelation}, e.Permissions...)
		got, err := sr.fga.BatchCheck(ctx, e.Store, authz.User(sess.Subject), authz.SystemObject(e.Route), relations, contextual)
		if err != nil {
			return d, err
		}
		d.access = got[authz.AccessRelation]
		for _, p := range e.Permissions {
			if got[p] {
				d.permissions = append(d.permissions, p)
			}
		}
		slices.Sort(d.permissions)
	}
	if err := sr.recordFirst(ctx, sess, e, d.access); err != nil {
		return d, err
	}

	sr.mu.Lock()
	sr.decisions[key] = d
	sr.mu.Unlock()
	return d, nil
}

// grantedGroups keeps only the person's groups that hold some role in the
// system: the others cannot change the answer, and OpenFGA takes at most 100
// contextual tuples per check.
func (sr *systemRouter) grantedGroups(ctx context.Context, systemID string, groups []string) ([]string, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	rows, err := sr.pool.Query(ctx, `
		SELECT DISTINCT g.group_name FROM role_grants g JOIN roles r ON r.id = g.role_id
		WHERE r.system_id = $1 AND g.group_name = ANY($2) ORDER BY g.group_name`, systemID, groups)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if len(out) > maxContextualTuples {
		slog.Warn("pessoa com mais grupos concedidos do que o OpenFGA aceita numa checagem; usando os primeiros",
			"sistema", systemID, "grupos", len(out))
		out = out[:maxContextualTuples]
	}
	return out, nil
}

// recordFirst audits the session's first entry into, or first refusal from,
// the system. Later requests of the same session record nothing.
func (sr *systemRouter) recordFirst(ctx context.Context, sess *Session, e catalogEntry, entered bool) error {
	column, action := "refused", "acesso_recusado"
	if entered {
		column, action = "entered", "entrar"
	}
	tx, err := sr.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE sessions SET `+column+` = array_append(`+column+`, $2)
		WHERE id_hash = $1 AND NOT ($2 = ANY(`+column+`))`, sess.idHash, e.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if err := (audit.Postgres{}).Write(ctx, tx, audit.Entry{
		Actor:  audit.Actor{Kind: audit.ActorPerson, ID: sess.Subject, Name: sess.Name},
		Action: action, TargetKind: "sistema", TargetID: e.ID, SystemID: e.ID,
		After: map[string]any{"route": e.Route},
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (sr *systemRouter) sweepLocked() {
	if time.Since(sr.swept) < time.Minute {
		return
	}
	for k, d := range sr.decisions {
		if time.Since(d.at) >= decisionTTL {
			delete(sr.decisions, k)
		}
	}
	sr.swept = time.Now()
}

type forwardKey struct{}

type forwardInfo struct {
	target *url.URL
	claims identity.Claims
	route  string
	name   string
}

// newSystemProxy forwards to whichever system the request context names, with
// an identity token whose audience is that system's route, and puts the Hub
// menu on the pages the system answers.
func newSystemProxy(signer *identity.Signer, hub string) http.Handler {
	var warned sync.Map // routes already warned about pages without the menu
	return &httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			info := pr.In.Context().Value(forwardKey{}).(forwardInfo)
			pr.SetURL(info.target)
			pr.SetXForwarded()
			pr.Out.Host = pr.In.Host
			pr.Out.Header.Del(identity.Header)
			stripHubCookies(pr.Out)
			tok, err := signer.Issue(info.claims, info.route)
			if err != nil {
				slog.Error("emitir token de identidade", "sistema", info.route, "erro", err)
				return
			}
			pr.Out.Header.Set(identity.Header, tok)
			hubmenu.PrepareRequest(pr.Out)
		},
		ModifyResponse: func(resp *http.Response) error {
			if hubmenu.Rewrite(resp.Request, resp) == hubmenu.Unsupported {
				info := resp.Request.Context().Value(forwardKey{}).(forwardInfo)
				if _, seen := warned.LoadOrStore(info.route, true); !seen {
					slog.Warn("página do sistema sem o menu do Hub: codificação não suportada; envie HTML sem compressão ou com gzip",
						"sistema", info.route, "codificacao", resp.Header.Get("Content-Encoding"))
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			info := r.Context().Value(forwardKey{}).(forwardInfo)
			slog.Error("encaminhar ao sistema", "sistema", info.route, "erro", err)
			hubPage(w, r, hub, http.StatusBadGateway, info.name+" está indisponível",
				"O sistema não respondeu. Tente de novo em alguns minutos; se continuar, avise o time responsável por "+info.name+".")
		},
	}
}

// wantsHTML tells a browser navigation apart from calls made by a page's code.
func wantsHTML(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if mode := r.Header.Get("Sec-Fetch-Mode"); mode != "" {
		return mode == "navigate"
	}
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}
