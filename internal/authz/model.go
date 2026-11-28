package authz

import (
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	openfgav1 "github.com/openfga/api/proto/openfga/v1"
	"github.com/openfga/language/pkg/go/transformer"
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
	defineAccess   = regexp.MustCompile(`^\s*define\s+access\s*:`)
	permissionName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	errLine        = regexp.MustCompile(`line=(\d+)`)
)

// Compile joins the Hub base module with a system's module and checks the
// rules of this stage: the system module only extends type system, and each of
// its relations is a permission granted to roles. An empty module yields the
// base model, with access as the only relation. It returns the model and the
// sorted permission names.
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
	perms, err := permissions(model)
	if err != nil {
		return nil, nil, err
	}
	return model, perms, nil
}

// precheck gives clear messages for what this stage does not accept, before
// the generic transformer errors would.
func precheck(module string) error {
	for i, line := range strings.Split(module, "\n") {
		if m := typeLine.FindStringSubmatch(line); m != nil {
			switch t := m[2]; {
			case t == "user" || t == "group" || t == "role":
				return &ModelError{Line: i + 1, Msg: fmt.Sprintf("o tipo %s é reservado ao Hub", t)}
			case t != "system":
				return &ModelError{Line: i + 1, Msg: fmt.Sprintf("o tipo %s não é aceito: regras por registro ainda não são suportadas, declare só permissões em extend type system", t)}
			case m[1] == "":
				return &ModelError{Line: i + 1, Msg: "use extend type system: o tipo system é declarado pelo Hub"}
			}
		}
		if defineAccess.MatchString(line) {
			return &ModelError{Line: i + 1, Msg: "a relação access é reservada ao Hub"}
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

func permissions(model *openfgav1.AuthorizationModel) ([]string, error) {
	var perms []string
	for _, td := range model.GetTypeDefinitions() {
		want, known := baseRelations[td.GetType()]
		if !known {
			return nil, &ModelError{Msg: fmt.Sprintf("o tipo %s não é aceito nesta etapa", td.GetType())}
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
				return nil, &ModelError{Msg: fmt.Sprintf("a permissão %q deve usar letras minúsculas, números e sublinhado, começando por letra", name)}
			}
			if _, direct := rewrite.GetUserset().(*openfgav1.Userset_This); !direct {
				return nil, &ModelError{Msg: fmt.Sprintf("a permissão %s deve ser atribuída diretamente: define %s: [role#assignee]", name, name)}
			}
			refs := td.GetMetadata().GetRelations()[name].GetDirectlyRelatedUserTypes()
			if len(refs) != 1 || refs[0].GetType() != "role" || refs[0].GetRelation() != "assignee" || refs[0].GetCondition() != "" {
				return nil, &ModelError{Msg: fmt.Sprintf("a permissão %s só pode ser atribuída a role#assignee", name)}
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
