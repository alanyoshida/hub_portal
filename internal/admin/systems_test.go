package admin

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/audit"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

func pngBase64(t *testing.T, c color.Color) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for x := 0; x < 4; x++ {
		for y := 0; y < 4; y++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func petsRegistration() map[string]any {
	return map[string]any{
		"name":             "Cadastro de Pets",
		"description":      "Cadastro dos pets atendidos",
		"route":            "cadastro-pets",
		"internal_address": "cadastro-pets.pets.svc.cluster.local:8080",
	}
}

func (h *harness) register(key string, body any) result {
	h.t.Helper()
	return h.call(http.MethodPut, "/api/registration/system", identity.Claims{}, body, "Authorization", "Bearer "+key)
}

func (h *harness) registerPets() (issuedKey, system) {
	h.t.Helper()
	k := h.issueKey("pipeline-pets")
	r := h.register(k.Value, petsRegistration())
	h.mustCode(r, http.StatusCreated)
	var sys system
	r.decode(h.t, &sys)
	return k, sys
}

func (h *harness) approve(id, group string) result {
	h.t.Helper()
	return h.call(http.MethodPost, "/api/admin/systems/"+id+"/approve", ana, map[string]string{"owner_group": group})
}

func (h *harness) systemStatus(id string) string {
	h.t.Helper()
	var st string
	_ = h.pool.QueryRow(context.Background(), `SELECT status FROM systems WHERE id = $1`, id).Scan(&st)
	return st
}

func (h *harness) auditActions(systemID string) []string {
	h.t.Helper()
	entries, err := audit.Query(context.Background(), h.pool, audit.Filter{SystemID: systemID})
	if err != nil {
		h.t.Fatal(err)
	}
	var out []string
	for i := len(entries) - 1; i >= 0; i-- {
		out = append(out, entries[i].Action)
	}
	return out
}

func TestFirstRegistrationCreatesPendingSystem(t *testing.T) {
	h := newHarness(t)
	k, sys := h.registerPets()

	if sys.Status != statusPending || sys.Route != "cadastro-pets" || sys.Name != "Cadastro de Pets" || sys.OwnerGroup != nil {
		t.Fatalf("sistema registrado = %+v", sys)
	}
	if n := h.count(`SELECT count(*) FROM registration_keys WHERE id = $1 AND system_id = $2`, k.ID, sys.ID); n != 1 {
		t.Fatal("a chave deveria ficar ligada ao sistema")
	}
	if got := h.auditActions(sys.ID); len(got) != 1 || got[0] != "registrar" {
		t.Fatalf("auditoria = %v", got)
	}
	entries, _ := audit.Query(context.Background(), h.pool, audit.Filter{SystemID: sys.ID})
	if entries[0].ActorKind != audit.ActorKey || entries[0].ActorName != "pipeline-pets" {
		t.Errorf("o autor do registro deveria ser a chave, pelo nome: %+v", entries[0])
	}
}

func TestRegistrationNeedsAValidKey(t *testing.T) {
	h := newHarness(t)
	h.mustCode(h.call(http.MethodPut, "/api/registration/system", identity.Claims{}, petsRegistration()), http.StatusUnauthorized)
	h.mustCode(h.register("hubk_inexistente", petsRegistration()), http.StatusUnauthorized)
	h.mustCode(h.call(http.MethodPut, "/api/registration/system", ana, petsRegistration()), http.StatusUnauthorized)
	if n := h.count(`SELECT count(*) FROM systems`); n != 0 {
		t.Fatal("nenhum sistema deveria ser criado")
	}
}

func TestRegistrationReportsEveryInvalidField(t *testing.T) {
	h := newHarness(t)
	k := h.issueKey("pipeline")
	r := h.register(k.Value, map[string]any{"description": "sem o resto"})
	h.mustCode(r, http.StatusBadRequest)
	var body struct {
		Campos map[string]string `json:"campos"`
	}
	r.decode(t, &body)
	for _, f := range []string{"name", "route", "internal_address"} {
		if body.Campos[f] == "" {
			t.Errorf("a resposta deveria indicar o campo %s: %s", f, r.Body)
		}
	}
	if n := h.count(`SELECT count(*) FROM systems`) + h.count(`SELECT count(*) FROM audit_log WHERE action = 'registrar'`); n != 0 {
		t.Fatal("registro recusado não pode criar sistema nem auditoria")
	}
}

func TestRouteValidation(t *testing.T) {
	h := newHarness(t)
	k := h.issueKey("pipeline")
	for _, route := range []string{"cadastro/pets", "Cadastro-Pets", "cadastro_pets", "-pets", "pets-", "pets.app", ""} {
		body := petsRegistration()
		body["route"] = route
		if r := h.register(k.Value, body); r.Code != http.StatusBadRequest {
			t.Errorf("rota %q: esperava 400, veio %d", route, r.Code)
		}
	}
	for _, route := range []string{"api", "admin", "assets", "editar", "notificacoes", "meus-sistemas", "sistemas"} {
		body := petsRegistration()
		body["route"] = route
		r := h.register(k.Value, body)
		if r.Code != http.StatusBadRequest || !strings.Contains(string(r.Body), "reservada") {
			t.Errorf("rota reservada %q: esperava 400 citando reserva, veio %d %s", route, r.Code, r.Body)
		}
	}

	h.registerPets()
	other := h.issueKey("outro time")
	for _, status := range []string{"pending", "approved", "disabled"} {
		h.pool.Exec(context.Background(), `UPDATE systems SET status = $1, owner_group = 'time-pets' WHERE route = 'cadastro-pets'`, status)
		if r := h.register(other.Value, petsRegistration()); r.Code != http.StatusConflict {
			t.Errorf("rota de sistema %s: esperava 409, veio %d", status, r.Code)
		}
	}
}

func TestInternalAddressValidation(t *testing.T) {
	h := newHarness(t)
	k := h.issueKey("pipeline")
	for _, addr := range []string{
		"cadastro-pets.pets.svc.cluster.local:8080",
		"cadastro-pets.pets.svc:80",
		"cadastro-pets.pets.svc",
	} {
		if msg := h.srv.validateInternalAddress(addr); msg != "" {
			t.Errorf("%q deveria ser aceito: %s", addr, msg)
		}
	}
	for _, addr := range []string{
		"pets.example.com", "example.com:443", "https://pets.pets.svc", "10.0.0.5:8080", "[::1]:80",
		"pets.pets.svc:0", "pets.pets.svc:99999", "pets", "hub-admin.hub.svc.cluster.local:18001", "pets.hub.svc",
	} {
		if msg := h.srv.validateInternalAddress(addr); msg == "" {
			t.Errorf("%q deveria ser recusado", addr)
		}
	}
	body := petsRegistration()
	body["internal_address"] = "pets.example.com"
	h.mustCode(h.register(k.Value, body), http.StatusBadRequest)
}

func TestRegistrationImage(t *testing.T) {
	h := newHarness(t)
	k := h.issueKey("pipeline")

	big := make([]byte, maxImageBytes+1)
	copy(big, []byte("\x89PNG\r\n\x1a\n"))
	for name, img := range map[string]string{
		"grande demais":   base64.StdEncoding.EncodeToString(big),
		"não é imagem":    base64.StdEncoding.EncodeToString([]byte("<html><script>alert(1)</script></html>")),
		"base64 inválido": "%%%",
	} {
		body := petsRegistration()
		body["image"] = img
		if r := h.register(k.Value, body); r.Code != http.StatusBadRequest {
			t.Errorf("%s: esperava 400, veio %d", name, r.Code)
		}
	}
	if n := h.count(`SELECT count(*) FROM systems`); n != 0 {
		t.Fatal("registro com imagem inválida não pode criar o sistema")
	}

	body := petsRegistration()
	body["image"] = pngBase64(t, color.RGBA{R: 200, A: 255})
	r := h.register(k.Value, body)
	h.mustCode(r, http.StatusCreated)
	var sys system
	r.decode(t, &sys)
	if !sys.HasImage || h.count(`SELECT count(*) FROM system_images WHERE system_id = $1 AND content_type = 'image/png'`, sys.ID) != 1 {
		t.Fatal("a imagem válida deveria ser guardada")
	}

	// A bad image on update leaves the current data alone.
	body["description"] = "nova descrição"
	body["image"] = base64.StdEncoding.EncodeToString(big)
	h.mustCode(h.register(k.Value, body), http.StatusBadRequest)
	if n := h.count(`SELECT count(*) FROM systems WHERE id = $1 AND description = 'Cadastro dos pets atendidos'`, sys.ID); n != 1 {
		t.Fatal("os dados atuais não podem mudar quando a imagem é recusada")
	}
}

func TestKeyOnlyUpdatesItsSystem(t *testing.T) {
	h := newHarness(t)
	k, sys := h.registerPets()

	other := petsRegistration()
	other["route"] = "agenda"
	h.mustCode(h.register(k.Value, other), http.StatusForbidden)
	if n := h.count(`SELECT count(*) FROM systems`); n != 1 {
		t.Fatal("a chave não pode criar outro sistema")
	}

	update := petsRegistration()
	update["description"] = "Versão 2"
	update["internal_address"] = "cadastro-pets-v2.pets.svc:8080"
	r := h.register(k.Value, update)
	h.mustCode(r, http.StatusOK)
	var got system
	r.decode(t, &got)
	if got.Status != statusPending || got.Description != "Versão 2" || got.InternalAddress != "cadastro-pets-v2.pets.svc:8080" {
		t.Fatalf("atualização de sistema pendente = %+v", got)
	}

	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)
	update["description"] = "Versão 3"
	r = h.register(k.Value, update)
	h.mustCode(r, http.StatusOK)
	r.decode(t, &got)
	if got.Status != statusApproved || got.OwnerGroup == nil || *got.OwnerGroup != "time-pets" || got.Description != "Versão 3" {
		t.Fatalf("atualização não pode mudar estado nem dono: %+v", got)
	}

	before := len(h.auditActions(sys.ID))
	h.mustCode(h.register(k.Value, update), http.StatusOK)
	if after := len(h.auditActions(sys.ID)); after != before {
		t.Fatal("reenviar os mesmos dados não deveria gerar auditoria")
	}
}

func TestApprovalNeedsOwnerGroup(t *testing.T) {
	h := newHarness(t)
	_, sys := h.registerPets()

	h.mustCode(h.approve(sys.ID, " / "), http.StatusBadRequest)
	if h.systemStatus(sys.ID) != statusPending {
		t.Fatal("aprovação sem grupo dono não pode mudar o estado")
	}
	r := h.approve(sys.ID, "/time-pets")
	h.mustCode(r, http.StatusOK)
	var got system
	r.decode(t, &got)
	if got.Status != statusApproved || *got.OwnerGroup != "time-pets" {
		t.Fatalf("aprovação = %+v", got)
	}
	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusConflict)
	h.mustCode(h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/approve", bruno, map[string]string{"owner_group": "time-pets"}), http.StatusForbidden)
}

func TestRefusalFreesRouteAndKey(t *testing.T) {
	h := newHarness(t)
	k, sys := h.registerPets()

	h.mustCode(h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/refuse", ana, map[string]string{"reason": ""}), http.StatusBadRequest)
	r := h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/refuse", ana, map[string]string{"reason": "Endereço errado"})
	h.mustCode(r, http.StatusOK)
	var got system
	r.decode(t, &got)
	if got.Status != statusRefused || got.RefusalReason == nil || *got.RefusalReason != "Endereço errado" {
		t.Fatalf("recusa = %+v", got)
	}
	if n := h.count(`SELECT count(*) FROM registration_keys WHERE id = $1 AND system_id IS NULL`, k.ID); n != 1 {
		t.Fatal("a recusa deveria desfazer o vínculo da chave")
	}

	r = h.register(k.Value, petsRegistration())
	h.mustCode(r, http.StatusCreated)
	var again system
	r.decode(t, &again)
	if again.ID == sys.ID || again.Status != statusPending {
		t.Fatalf("novo registro depois da recusa deveria criar outro sistema pendente: %+v", again)
	}
	h.mustCode(h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/refuse", ana, map[string]string{"reason": "de novo"}), http.StatusConflict)
}

func TestDisableEnableAndOwnerChange(t *testing.T) {
	h := newHarness(t)
	_, sys := h.registerPets()
	post := func(action string, body any) result {
		return h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/"+action, ana, body)
	}

	h.mustCode(post("disable", nil), http.StatusConflict)
	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)
	h.mustCode(post("enable", nil), http.StatusConflict)
	h.mustCode(post("disable", nil), http.StatusOK)
	if h.systemStatus(sys.ID) != statusDisabled {
		t.Fatal("deveria estar desativado")
	}

	r := h.call(http.MethodPut, "/api/admin/systems/"+sys.ID+"/owner", ana, map[string]string{"owner_group": "veterinarios"})
	h.mustCode(r, http.StatusOK)
	r = post("enable", nil)
	h.mustCode(r, http.StatusOK)
	var got system
	r.decode(t, &got)
	if got.Status != statusApproved || *got.OwnerGroup != "veterinarios" || got.Route != "cadastro-pets" || got.Description != "Cadastro dos pets atendidos" {
		t.Fatalf("reativação deveria manter os dados: %+v", got)
	}

	var me meResponse
	h.call(http.MethodGet, "/api/me", bruno, nil).decode(t, &me)
	if len(me.OwnedSystems) != 0 {
		t.Fatal("o grupo anterior deixa de ser dono")
	}
	h.call(http.MethodGet, "/api/me", carla, nil).decode(t, &me)
	if len(me.OwnedSystems) != 1 {
		t.Fatal("o novo grupo passa a ser dono")
	}

	h.mustCode(h.call(http.MethodPut, "/api/admin/systems/"+sys.ID+"/owner", carla, map[string]string{"owner_group": "veterinarios"}), http.StatusForbidden)
	h.mustCode(post("nao-existe", nil), http.StatusNotFound)
	h.mustCode(h.call(http.MethodPost, "/api/admin/systems/00000000-0000-0000-0000-000000000000/disable", ana, nil), http.StatusNotFound)
}

func TestPresentationEditing(t *testing.T) {
	h := newHarness(t)
	_, sys := h.registerPets()
	_, other := func() (issuedKey, system) {
		k := h.issueKey("pipeline-agenda")
		body := petsRegistration()
		body["route"], body["name"] = "agenda", "Agenda"
		r := h.register(k.Value, body)
		var s system
		r.decode(t, &s)
		return k, s
	}()
	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)
	h.mustCode(h.approve(other.ID, "time-agenda"), http.StatusOK)
	patch := func(who identity.Claims, id string, body any) result {
		return h.call(http.MethodPatch, "/api/systems/"+id, who, body)
	}

	r := patch(bruno, sys.ID, map[string]any{"description": "Editado pelo dono", "image": pngBase64(t, color.RGBA{G: 200, A: 255})})
	h.mustCode(r, http.StatusOK)
	var got system
	r.decode(t, &got)
	if got.Description != "Editado pelo dono" || got.Name != "Cadastro de Pets" || !got.HasImage {
		t.Fatalf("edição do dono = %+v", got)
	}

	h.mustCode(patch(bruno, other.ID, map[string]any{"description": "invasão"}), http.StatusForbidden)
	h.mustCode(patch(carla, sys.ID, map[string]any{"description": "invasão"}), http.StatusForbidden)
	h.mustCode(patch(bruno, sys.ID, map[string]any{"route": "outra"}), http.StatusForbidden)
	h.mustCode(patch(bruno, sys.ID, map[string]any{"internal_address": "x.y.svc"}), http.StatusForbidden)
	h.mustCode(patch(ana, sys.ID, map[string]any{"route": "outra"}), http.StatusBadRequest)
	h.mustCode(patch(bruno, sys.ID, map[string]any{"name": ""}), http.StatusBadRequest)
	if n := h.count(`SELECT count(*) FROM systems WHERE route = 'cadastro-pets' AND description = 'Editado pelo dono'`); n != 1 {
		t.Fatal("edições recusadas não podem alterar o sistema")
	}

	h.mustCode(patch(ana, other.ID, map[string]any{"name": "Agenda Clínica"}), http.StatusOK)

	h.mustCode(h.call(http.MethodGet, "/api/systems/"+sys.ID, bruno, nil), http.StatusOK)
	h.mustCode(h.call(http.MethodGet, "/api/systems/"+sys.ID, carla, nil), http.StatusForbidden)

	img := h.call(http.MethodGet, "/api/systems/"+sys.ID+"/image", bruno, nil)
	h.mustCode(img, http.StatusOK)
	if img.Resp.Header.Get("Content-Type") != "image/png" || img.Resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("cabeçalhos da imagem: %v", img.Resp.Header)
	}
	h.mustCode(h.call(http.MethodGet, "/api/systems/"+sys.ID+"/image", carla, nil), http.StatusNotFound)
}

func TestListSystemsByStatus(t *testing.T) {
	h := newHarness(t)
	_, pets := h.registerPets()
	h.insertSystem("Agenda", "agenda", "approved", "time-agenda")

	r := h.call(http.MethodGet, "/api/admin/systems?status=pending", ana, nil)
	h.mustCode(r, http.StatusOK)
	var body struct {
		Systems []system `json:"systems"`
	}
	r.decode(t, &body)
	if len(body.Systems) != 1 || body.Systems[0].ID != pets.ID || body.Systems[0].InternalAddress == "" || body.Systems[0].RegisteredAt.IsZero() {
		t.Fatalf("lista de pendentes = %+v", body.Systems)
	}
	h.call(http.MethodGet, "/api/admin/systems", ana, nil).decode(t, &body)
	if len(body.Systems) != 2 {
		t.Fatalf("lista completa deveria ter 2 sistemas, veio %d", len(body.Systems))
	}
	h.mustCode(h.call(http.MethodGet, "/api/admin/systems?status=xyz", ana, nil), http.StatusBadRequest)
	h.mustCode(h.call(http.MethodGet, "/api/admin/systems", bruno, nil), http.StatusForbidden)
}

func TestEveryLifecycleChangeIsAudited(t *testing.T) {
	h := newHarness(t)
	k, sys := h.registerPets()
	update := petsRegistration()
	update["description"] = "v2"
	h.mustCode(h.register(k.Value, update), http.StatusOK)
	h.mustCode(h.approve(sys.ID, ""), http.StatusBadRequest)
	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)
	h.mustCode(h.call(http.MethodPatch, "/api/systems/"+sys.ID, bruno, map[string]any{"name": "Pets"}), http.StatusOK)
	h.mustCode(h.call(http.MethodPatch, "/api/systems/"+sys.ID, carla, map[string]any{"name": "x"}), http.StatusForbidden)
	h.mustCode(h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/disable", ana, nil), http.StatusOK)
	h.mustCode(h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/disable", ana, nil), http.StatusConflict)
	h.mustCode(h.call(http.MethodPut, "/api/admin/systems/"+sys.ID+"/owner", ana, map[string]string{"owner_group": "outro"}), http.StatusOK)
	h.mustCode(h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/enable", ana, nil), http.StatusOK)

	got := h.auditActions(sys.ID)
	want := []string{"registrar", "atualizar_registro", "aprovar", "editar_apresentacao", "desativar", "trocar_dono", "reativar"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("auditoria = %v, esperava %v", got, want)
	}

	_, refused := func() (issuedKey, system) {
		k2 := h.issueKey("outro")
		b := petsRegistration()
		b["route"] = "agenda"
		var s system
		h.register(k2.Value, b).decode(t, &s)
		return k2, s
	}()
	h.mustCode(h.call(http.MethodPost, "/api/admin/systems/"+refused.ID+"/refuse", ana, map[string]string{"reason": "duplicado"}), http.StatusOK)
	if got := h.auditActions(refused.ID); strings.Join(got, ",") != "registrar,recusar" {
		t.Fatalf("auditoria da recusa = %v", got)
	}
}
