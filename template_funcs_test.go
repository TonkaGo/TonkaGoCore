package tonkago

import (
	"html/template"
	"io"
	"strings"
	"testing"
)

type funcBundle struct {
	testBundle
	key   string
	funcs template.FuncMap
}

func (b funcBundle) Manifest() BundleManifest { return BundleManifest{Key: b.key, Name: b.key} }

func (b funcBundle) TemplateFuncs() template.FuncMap { return b.funcs }

func TestCollectTemplateFuncs(t *testing.T) {
	text := func(value string) func() string { return func() string { return value } }
	shop := funcBundle{key: "my-shop", funcs: template.FuncMap{"myShopPrice": text("bundle"), "myShopTax": text("tax")}}

	options := &runOptions{}
	WithTemplateFuncs(template.FuncMap{"myShopPrice": text("project")})(options)
	WithTemplateFuncs(template.FuncMap{"own": text("own")})(options)
	funcs, err := collectTemplateFuncs(options.templateFuncs, []Bundle{testBundle{}, shop})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := template.Must(template.New("").Funcs(funcs).Parse(`{{ myShopPrice }} {{ myShopTax }} {{ own }}`)).Execute(&out, nil); err != nil {
		t.Fatal(err)
	}
	if out.String() != "project tax own" {
		t.Errorf("rendered %q", out.String())
	}

	for want, bundles := range map[string][]Bundle{
		`"price" must have a name such as shopPrice`:      {funcBundle{key: "shop", funcs: template.FuncMap{"price": text("")}}},
		`"shopping" must have a name such as shopPrice`:   {funcBundle{key: "shop", funcs: template.FuncMap{"shopping": text("")}}},
		`"shopPlusTax" belongs to another bundle`:         {funcBundle{key: "shop", funcs: template.FuncMap{"shopPlusTax": text("")}}, funcBundle{key: "shop-plus", funcs: template.FuncMap{"shopPlusTax": text("")}}},
		`returns template.HTML, which skips the escaping`: {funcBundle{key: "shop", funcs: template.FuncMap{"shopBadge": func() template.HTML { return "" }}}},
		`bundle shop: invalid template function`:          {funcBundle{key: "shop", funcs: template.FuncMap{"shopPrice": "text"}}},
	} {
		if _, err := collectTemplateFuncs(nil, bundles); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want %s", err, want)
		}
	}
	// An update checks the new image with this command before it goes online.
	if err := Run([]string{"version", "--check"}, io.Discard, WithTemplateFuncs(template.FuncMap{"broken": 1})); err == nil {
		t.Error("a broken function was accepted")
	}
}
