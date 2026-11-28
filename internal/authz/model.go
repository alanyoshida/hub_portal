package authz

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	openfgav1 "github.com/openfga/api/proto/openfga/v1"
	"github.com/openfga/language/pkg/go/transformer"
	"github.com/openfga/openfga/pkg/typesystem"
)

//go:embed hub.fga
var baseModule string

// AccessRelation is the relation on system that any role of the system grants.
const AccessRelation = "access"

// ModelError explains why a system's module was refused. Line is 1-based and
// zero when the problem is not tied to a line.
type ModelError struct {
	Line int
	Msg  string
}

func (e *ModelError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("linha %d: %s", e.Line, e.Msg)
	}
	return e.Msg
}

var (
	typeLine       = regexp.MustCompile(`^\s*(extend\s+)?type\s+([A-Za-z0-9_-]+)`)
	defineLine     = regexp.MustCompile(`^\s*define\s+([A-Za-z0-9_-]+)\s*:`)
	conditionLine  = regexp.MustCompile(`^\s*condition\s+`)
	defineAccess   = regexp.MustCompile(`^\s*define\s+access\s*:`)
	permissionName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	errLine        = regexp.MustCompile(`line=(\d+)`)
)

// Compile joins the Hub base module with a system's module and checks the
// rules: the module extends type system with permissions granted to roles, and
// may declare types of its own for record-level rules, which never reach role
// or system. An empty module yields the base model, with access as the only
// relation. It returns the model and the sorted permission names.
func Compile(module string) (*openfgav1.AuthorizationModel, []string, error) {
	files := []transformer.ModuleFile{{Name: "hub.fga", Contents: baseModule}}
	if strings.TrimSpace(module) != "" {
		if err := precheck(module); err != nil {
			return nil, nil, err
		}
		files = append(files, transformer.ModuleFile{Name: "sistema.fga", Contents: module})
	}
	model, err := transformer.TransformModuleFilesToModel(files, "1.2")
	if err != nil {
		return nil, nil, moduleError(err)
	}
	lines := indexLines(module)
	perms, err := permissions(model, lines)
	if err != nil {
		return nil, nil, err
	}
	if err := checkOwnTypes(model, lines); err != nil {
		return nil, nil, err
	}
	if _, err := typesystem.NewAndValidate(context.Background(), model); err != nil {
		return nil, nil, &ModelError{Msg: "modelo inválido: " + err.Error()}
	}
	return model, perms, nil
}

// OwnTypes lists the types a system declared for record-level rules, sorted.
func OwnTypes(model *openfgav1.AuthorizationModel) []string {
	var out []string
	for _, td := range model.GetTypeDefinitions() {
		if _, base := baseRelations[td.GetType()]; !base {
			out = append(out, td.GetType())
		}
	}
	slices.Sort(out)
	return out
}

// IsHubType says whether a type belongs to the Hub's base module.
func IsHubType(t string) bool {
	_, ok := baseRelations[t]
	return ok
}

// precheck gives clear messages for what is never accepted, before the
// generic transformer errors would.
func precheck(module string) error {
	for i, line := range strings.Split(module, "\n") {
		if m := typeLine.FindStringSubmatch(line); m != nil {
			switch t := m[2]; {
			case t == "user" || t == "group" || t == "role":
				return &ModelError{Line: i + 1, Msg: fmt.Sprintf("o tipo %s é reservado ao Hub", t)}
			case t == "system" && m[1] == "":
				return &ModelError{Line: i + 1, Msg: "use extend type system: o tipo system é declarado pelo Hub"}
			case t != "system" && m[1] != "":
				return &ModelError{Line: i + 1, Msg: fmt.Sprintf("declare o tipo %s com type %s: só o tipo system é estendido", t, t)}
			case t != "system" && !permissionName.MatchString(t):
				return &ModelError{Line: i + 1, Msg: fmt.Sprintf("o tipo %q deve usar letras minúsculas, números e sublinhado, começando por letra", t)}
			}
		}
		if defineAccess.MatchString(line) {
			return &ModelError{Line: i + 1, Msg: "a relação access é reservada ao Hub"}
		}
		if conditionLine.MatchString(line) {
			return &ModelError{Line: i + 1, Msg: "condições não são aceitas nos modelos dos sistemas"}
		}
	}
	return nil
}

// moduleLines maps "type" and "type#relation" to their 1-based line in the
// system's module, so later checks can point at the line.
type moduleLines map[string]int

func indexLines(module string) moduleLines {
	lines := moduleLines{}
	current := ""
	for i, line := range strings.Split(module, "\n") {
		if m := typeLine.FindStringSubmatch(line); m != nil {
			current = m[2]
			lines[current] = i + 1
			continue
		}
		if m := defineLine.FindStringSubmatch(line); m != nil && current != "" {
			lines[current+"#"+m[1]] = i + 1
		}
	}
	return lines
}

func (l moduleLines) err(typ, rel, msg string) *ModelError {
	key := typ
	if rel != "" {
		key += "#" + rel
	}
	return &ModelError{Line: l[key], Msg: msg}
}

// checkOwnTypes enforces what record-level types may reference: people,
// members of groups and the system's own types, never role or system.
func checkOwnTypes(model *openfgav1.AuthorizationModel, lines moduleLines) error {
	own := map[string]bool{}
	for _, t := range OwnTypes(model) {
		own[t] = true
	}
	for _, td := range model.GetTypeDefinitions() {
		typ := td.GetType()
		if !own[typ] {
			continue
		}
		for name := range td.GetRelations() {
			if !permissionName.MatchString(name) {
				return lines.err(typ, name, fmt.Sprintf("a relação %s#%s deve usar letras minúsculas, números e sublinhado, começando por letra", typ, name))
			}
			for _, ref := range td.GetMetadata().GetRelations()[name].GetDirectlyRelatedUserTypes() {
				where := fmt.Sprintf("a relação %s#%s", typ, name)
				switch {
				case ref.GetCondition() != "":
					return lines.err(typ, name, where+" não pode usar condições")
				case ref.GetWildcard() != nil:
					return lines.err(typ, name, where+" não pode usar curinga (:*)")
				case ref.GetType() == "role" || ref.GetType() == "system":
					return lines.err(typ, name, fmt.Sprintf("%s não pode referir %s: roles e acesso ao sistema são do Hub", where, ref.GetType()))
				case ref.GetType() == "user" && ref.GetRelation() == "":
				case ref.GetType() == "group" && ref.GetRelation() == "member":
				case own[ref.GetType()]:
				default:
					return lines.err(typ, name, fmt.Sprintf("%s só aceita user, group#member e tipos do próprio sistema", where))
				}
			}
		}
	}
	return nil
}

func moduleError(err error) error {
	var multi *transformer.ModuleValidationMultipleError
	if errors.As(err, &multi) && len(multi.Errors) > 0 {
		first := multi.Errors[0]
		var single *transformer.ModuleTransformationSingleError
		if errors.As(first, &single) && single.File != "" && single.File != "sistema.fga" {
			return &ModelError{Msg: single.Msg}
		}
		return lineError(first.Error())
	}
	return lineError(err.Error())
}

// lineError turns the transformer's 0-based "line=N" into a 1-based line.
func lineError(msg string) *ModelError {
	e := &ModelError{Msg: msg}
	if m := errLine.FindStringSubmatch(msg); m != nil {
		n, _ := strconv.Atoi(m[1])
		e.Line = n + 1
	}
	if i := strings.Index(msg, ": "); i >= 0 && strings.Contains(msg[:i], "line=") {
		e.Msg = msg[i+2:]
	}
	return e
}

var baseRelations = map[string][]string{
	"user":   {},
	"group":  {"member"},
	"role":   {"assignee"},
	"system": {AccessRelation},
}

func permissions(model *openfgav1.AuthorizationModel, lines moduleLines) ([]string, error) {
	var perms []string
	for _, td := range model.GetTypeDefinitions() {
		want, known := baseRelations[td.GetType()]
		if !known {
			continue
		}
		if td.GetType() != "system" {
			if len(td.GetRelations()) != len(want) {
				return nil, &ModelError{Msg: fmt.Sprintf("o tipo %s é reservado ao Hub e não pode ser estendido", td.GetType())}
			}
			continue
		}
		for name, rewrite := range td.GetRelations() {
			if name == AccessRelation {
				continue
			}
			if !permissionName.MatchString(name) {
				return nil, lines.err("system", name, fmt.Sprintf("a permissão %q deve usar letras minúsculas, números e sublinhado, começando por letra", name))
			}
			if _, direct := rewrite.GetUserset().(*openfgav1.Userset_This); !direct {
				return nil, lines.err("system", name, fmt.Sprintf("a permissão %s deve ser atribuída diretamente: define %s: [role#assignee]", name, name))
			}
			refs := td.GetMetadata().GetRelations()[name].GetDirectlyRelatedUserTypes()
			if len(refs) != 1 || refs[0].GetType() != "role" || refs[0].GetRelation() != "assignee" || refs[0].GetCondition() != "" {
				return nil, lines.err("system", name, fmt.Sprintf("a permissão %s só pode ser atribuída a role#assignee", name))
			}
			perms = append(perms, name)
		}
	}
	slices.Sort(perms)
	if perms == nil {
		perms = []string{}
	}
	return perms, nil
}
