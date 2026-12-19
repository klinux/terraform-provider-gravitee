package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Esquema minimo com os atributos que o modifier le. O tipo precisa bater
// com o que o framework monta, senao GetAttribute falha.
func esquemaSync() tftypes.Object {
	return tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"definition":   tftypes.String,
		"deploy":       tftypes.Bool,
		"synchronized": tftypes.Bool,
	}}
}

const defBase = `{"name":"x","gravitee":"2.0.0"}`

func valorSync(deploy, sync *bool) tftypes.Value {
	return valorSyncDef(defBase, deploy, sync)
}

func valorSyncDef(def string, deploy, sync *bool) tftypes.Value {
	v := func(b *bool) tftypes.Value {
		if b == nil {
			return tftypes.NewValue(tftypes.Bool, nil)
		}
		return tftypes.NewValue(tftypes.Bool, *b)
	}
	return tftypes.NewValue(esquemaSync(), map[string]tftypes.Value{
		"definition":   tftypes.NewValue(tftypes.String, def),
		"deploy":       v(deploy),
		"synchronized": v(sync),
	})
}

func TestDeployPendente(t *testing.T) {
	sim, nao := true, false

	casos := []struct {
		nome        string
		criando     bool
		deploy      bool
		noState     *bool
		querUnknown bool
		querValor   *bool
	}{
		{
			nome:    "create nao mexe: o valor sai do apply",
			criando: true, deploy: true,
		},
		{
			nome:   "dessincronizada com deploy ligado vira desconhecido, gerando diff",
			deploy: true, noState: &nao, querUnknown: true,
		},
		{
			nome:   "sincronizada preserva o state, sem ruido no plan",
			deploy: true, noState: &sim, querValor: &sim,
		},
		{
			nome:   "dessincronizada com deploy desligado nao gera diff",
			deploy: false, noState: &nao, querValor: &nao,
		},
		{
			nome:   "valor nulo no state nao gera diff",
			deploy: true, noState: nil, querValor: nil,
		},
	}

	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			esq := esquemaSync()
			estado := tfsdk.State{Raw: valorSync(&c.deploy, c.noState), Schema: schemaDeTeste()}
			if c.criando {
				estado.Raw = tftypes.NewValue(esq, nil)
			}
			req := planmodifier.BoolRequest{
				State: estado,
				Plan:  tfsdk.Plan{Raw: valorSync(&c.deploy, c.noState), Schema: schemaDeTeste()},
			}
			if c.noState == nil {
				req.StateValue = types.BoolNull()
			} else {
				req.StateValue = types.BoolValue(*c.noState)
			}
			resp := &planmodifier.BoolResponse{PlanValue: req.StateValue}

			deployPendente{}.PlanModifyBool(context.Background(), req, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostico inesperado: %v", resp.Diagnostics)
			}
			switch {
			case c.criando:
				// nao mexeu: segue o que entrou
			case c.querUnknown:
				if !resp.PlanValue.IsUnknown() {
					t.Fatalf("esperava desconhecido (para gerar diff), veio %v", resp.PlanValue)
				}
			case c.querValor == nil:
				if !resp.PlanValue.IsNull() {
					t.Fatalf("esperava nulo, veio %v", resp.PlanValue)
				}
			default:
				if resp.PlanValue.IsUnknown() || resp.PlanValue.ValueBool() != *c.querValor {
					t.Fatalf("esperava %v, veio %v", *c.querValor, resp.PlanValue)
				}
			}
		})
	}
}

// schemaDeTeste devolve o esquema real do recurso, para o GetAttribute do
// modifier encontrar o atributo "deploy".
func schemaDeTeste() schema.Schema {
	var resp resource.SchemaResponse
	(&apiResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)
	return resp.Schema
}

var _ = attr.Value(types.BoolNull())

// API sincronizada e Update que escreve com deploy = false: o apply deixa o
// gateway para tras e o core recusava o resultado ("synchronized: was
// cty.True, but now cty.False"). O plano tem de deixar o valor para o apply.
func TestDeployPendenteQuandoUpdateEscreve(t *testing.T) {
	sim, nao := true, false
	casos := []struct {
		nome                  string
		defState, defPlano    string
		deployState, deployPl bool
		querUnknown           bool
	}{
		{"definicao muda com deploy desligado", defBase, `{"name":"y","gravitee":"2.0.0"}`, false, false, true},
		{"definicao muda e deploy passa de ligado a desligado", defBase, `{"name":"y","gravitee":"2.0.0"}`, true, false, true},
		{"so o deploy muda", defBase, defBase, true, false, true},
		{"nada muda: preserva o state", defBase, defBase, true, true, false},
		{"mesma definicao com outra formatacao: preserva", defBase, `{ "gravitee": "2.0.0", "name": "x" }`, true, true, false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			req := planmodifier.BoolRequest{
				State:      tfsdk.State{Raw: valorSyncDef(c.defState, &c.deployState, &sim), Schema: schemaDeTeste()},
				Plan:       tfsdk.Plan{Raw: valorSyncDef(c.defPlano, &c.deployPl, &sim), Schema: schemaDeTeste()},
				StateValue: types.BoolValue(true),
			}
			resp := &planmodifier.BoolResponse{PlanValue: req.StateValue}
			deployPendente{}.PlanModifyBool(context.Background(), req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostico inesperado: %v", resp.Diagnostics)
			}
			if resp.PlanValue.IsUnknown() != c.querUnknown {
				t.Fatalf("desconhecido=%v, esperava %v", resp.PlanValue.IsUnknown(), c.querUnknown)
			}
			if !c.querUnknown && !resp.PlanValue.ValueBool() {
				t.Fatalf("esperava preservar true do state, veio %v", resp.PlanValue)
			}
		})
	}
	_ = nao
}
