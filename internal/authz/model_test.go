package authz

import (
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const petsModule = `module cadastro-pets

extend type system
  relations
    define pets_ler: [role#assignee]
    define pets_criar: [role#assignee]
    define pets_excluir: [role#assignee]
`

func TestCompileValidModule(t *testing.T) {
	model, perms, err := Compile(petsModule)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(perms, []string{"pets_criar", "pets_excluir", "pets_ler"}) {
		t.Fatalf("permissões = %v", perms)
	}
	var types []string
	for _, td := range model.GetTypeDefinitions() {
		types = append(types, td.GetType())
	}
	slices.Sort(types)
	if !slices.Equal(types, []string{"group", "role", "system", "user"}) {
		t.Fatalf("tipos = %v", types)
	}
}

func TestCompileEmptyModuleGivesBaseModel(t *testing.T) {
	_, perms, err := Compile("  \n")
	if err != nil || len(perms) != 0 || perms == nil {
		t.Fatalf("módulo vazio deveria gerar o modelo base sem permissões: %v %v", perms, err)
	}
}

func TestCompileRefusals(t *testing.T) {
	cases := []struct {
		name, module, want string
		line               int
	}{
		{"tipo extra", "module x\n\nextend type system\n  relations\n    define ler: [role#assignee]\n\ntype pet\n  relations\n    define dono: [user]\n", "regras por registro", 7},
		{"tipo reservado", "module x\n\nextend type role\n  relations\n    define chefe: [user]\n", "reservado", 3},
		{"type system sem extend", "module x\n\ntype system\n  relations\n    define ler: [role#assignee]\n", "extend type system", 3},
		{"access reservado", "module x\n\nextend type system\n  relations\n    define access: [role#assignee]\n", "access é reservada", 5},
		{"atribuição a user", "module x\n\nextend type system\n  relations\n    define ler: [user]\n", "role#assignee", 0},
		{"relação derivada", "module x\n\nextend type system\n  relations\n    define ler: [role#assignee]\n    define ver: ler\n", "atribuída diretamente", 0},
		{"nome inválido", "module x\n\nextend type system\n  relations\n    define LerPets: [role#assignee]\n", "letras minúsculas", 0},
		{"erro de sintaxe", "module x\n\nextend type system\n  relations\n    define ler [role#assignee]\n", "", 5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := Compile(c.module)
			var me *ModelError
			if !errors.As(err, &me) {
				t.Fatalf("esperava ModelError, veio %v", err)
			}
			if c.want != "" && !strings.Contains(me.Msg, c.want) {
				t.Errorf("mensagem %q deveria conter %q", me.Msg, c.want)
			}
			if c.line != 0 && me.Line != c.line {
				t.Errorf("linha = %d, esperava %d (%s)", me.Line, c.line, me.Msg)
			}
		})
	}
}

// TestDocumentedModuleCompiles keeps docs/permission-model.md honest.
func TestDocumentedModuleCompiles(t *testing.T) {
	doc, err := os.ReadFile("../../docs/permission-model.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)## Exemplo de módulo\\s+```fga\\n(.*?)```").FindSubmatch(doc)
	if m == nil {
		t.Fatal("exemplo de módulo não encontrado no documento")
	}
	_, perms, err := Compile(string(m[1]))
	if err != nil {
		t.Fatalf("o exemplo do documento deveria ser aceito: %v", err)
	}
	if !slices.Equal(perms, []string{"pets_criar", "pets_excluir", "pets_ler"}) {
		t.Fatalf("permissões do exemplo = %v", perms)
	}
}
