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

// own builds a module with one permission and a pet type whose relations are
// the given lines; the first relation line is line 9.
func own(relations string) string {
	return "module x\n\nextend type system\n  relations\n    define ler: [role#assignee]\n\ntype pet\n  relations\n" + relations
}

const clinicModule = `module cadastro-pets

extend type system
  relations
    define pets_ler: [role#assignee]

type clinic
  relations
    define member: [user, group#member]

type pet
  relations
    define clinic: [clinic]
    define editor: member from clinic
`

func TestCompileRecordTypes(t *testing.T) {
	model, perms, err := Compile(clinicModule)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(perms, []string{"pets_ler"}) {
		t.Fatalf("as permissões gerais deveriam ser só as de system: %v", perms)
	}
	if got := OwnTypes(model); !slices.Equal(got, []string{"clinic", "pet"}) {
		t.Fatalf("tipos próprios = %v", got)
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
		{"tipo próprio refere role", own("    define editor: [role#assignee]\n"), "não pode referir role", 9},
		{"tipo próprio refere system", own("    define editor: [system]\n"), "não pode referir system", 9},
		{"tipo próprio com curinga", own("    define editor: [user:*]\n"), "curinga", 9},
		{"tipo próprio com grupo sem member", own("    define editor: [group]\n"), "só aceita user, group#member", 9},
		{"tipo próprio com condição", own("    define editor: [user with dentro]\n\ncondition dentro(x: int) {\n  x < 10\n}\n"), "condições", 11},
		{"tipo próprio por extend", "module x\n\nextend type pet\n  relations\n    define dono: [user]\n", "type pet", 3},
		{"nome de tipo inválido", "module x\n\ntype Pet\n  relations\n    define dono: [user]\n", "letras minúsculas", 3},
		{"nome de relação inválido", own("    define Editor: [user]\n"), "letras minúsculas", 9},
		{"relação inexistente", own("    define editor: dono from clinica\n"), "modelo inválido", 0},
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
	model, perms, err := Compile(string(m[1]))
	if err != nil {
		t.Fatalf("o exemplo do documento deveria ser aceito: %v", err)
	}
	if got := OwnTypes(model); !slices.Equal(got, []string{"clinic", "pet"}) {
		t.Fatalf("tipos próprios do exemplo = %v", got)
	}
	if !slices.Equal(perms, []string{"pets_criar", "pets_excluir", "pets_ler"}) {
		t.Fatalf("permissões do exemplo = %v", perms)
	}
}
