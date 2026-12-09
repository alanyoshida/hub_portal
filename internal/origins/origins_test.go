package origins

import "testing"

func TestParseAndBuild(t *testing.T) {
	o, err := Parse("https://Hub.Empresa/", "https://{rota}.sistemas.empresa/")
	if err != nil {
		t.Fatal(err)
	}
	if o.Hub() != "https://hub.empresa" {
		t.Errorf("Hub = %q", o.Hub())
	}
	if got := o.System("cadastro-pets"); got != "https://cadastro-pets.sistemas.empresa" {
		t.Errorf("System = %q", got)
	}
	for host, want := range map[string]string{
		"cadastro-pets.sistemas.empresa":     "cadastro-pets",
		"Cadastro-Pets.Sistemas.Empresa:443": "cadastro-pets",
	} {
		if r, ok := o.RouteForHost(host); !ok || r != want {
			t.Errorf("RouteForHost(%q) = %q, %v", host, r, ok)
		}
	}
	for _, host := range []string{"hub.empresa", "sistemas.empresa", ".sistemas.empresa", "a.b.sistemas.empresa", "x.sistemas.empresa:8443", "x.sistemas.empresa.evil", "-x.sistemas.empresa"} {
		if r, ok := o.RouteForHost(host); ok {
			t.Errorf("RouteForHost(%q) deveria recusar, veio %q", host, r)
		}
	}
	if !o.IsHub("hub.empresa") || !o.IsHub("HUB.empresa:443") || o.IsHub("hub.empresa:8443") || o.IsHub("x.sistemas.empresa") {
		t.Error("IsHub errado")
	}
}

func TestLocalPorts(t *testing.T) {
	o, err := Parse("http://localhost:18300", "http://{rota}.localhost:18300")
	if err != nil {
		t.Fatal(err)
	}
	if got := o.System("agenda"); got != "http://agenda.localhost:18300" {
		t.Errorf("System = %q", got)
	}
	if r, ok := o.RouteForHost("agenda.localhost:18300"); !ok || r != "agenda" {
		t.Errorf("RouteForHost = %q %v", r, ok)
	}
	if _, ok := o.RouteForHost("agenda.localhost"); ok {
		t.Error("porta diferente deveria ser recusada")
	}
	if !o.IsHub("localhost:18300") || o.IsHub("localhost") {
		t.Error("IsHub com porta errado")
	}
}

func TestParseRejects(t *testing.T) {
	for _, c := range []struct{ hub, sys string }{
		{"https://hub.empresa", "https://sistemas.empresa"},
		{"https://hub.empresa", "https://x.{rota}.empresa"},
		{"https://hub.empresa", "https://{rota}.sistemas.empresa/app"},
		{"https://hub.empresa", "ftp://{rota}.sistemas.empresa"},
		{"https://hub.empresa", "https://{rota}{rota}.empresa"},
		{"https://hub.empresa", "https://{rota}"},
		{"https://hub.empresa/hub", "https://{rota}.sistemas.empresa"},
		{"https://app.empresa", "https://{rota}.empresa"},
	} {
		if _, err := Parse(c.hub, c.sys); err == nil {
			t.Errorf("Parse(%q, %q) deveria falhar", c.hub, c.sys)
		}
	}
}

func TestSameOrigin(t *testing.T) {
	if !SameOrigin("https://hub.empresa", "https", "hub.empresa:443") {
		t.Error("mesma origem com porta padrão")
	}
	for _, o := range []string{"https://x.sistemas.empresa", "http://hub.empresa", "null", ""} {
		if SameOrigin(o, "https", "hub.empresa") {
			t.Errorf("%q não é a origem do Hub", o)
		}
	}
}
