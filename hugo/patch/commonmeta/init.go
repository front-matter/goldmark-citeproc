package commonmeta

import (
	"context"

	"github.com/gohugoio/hugo/deps"
	"github.com/gohugoio/hugo/tpl/internal"
)

const name = "commonmeta"

func init() {
	internal.AddTemplateFuncsNamespace(func(*deps.Deps) *internal.TemplateFuncsNamespace {
		ns := &Namespace{}
		return &internal.TemplateFuncsNamespace{
			Name:    name,
			Context: func(context.Context, ...any) (any, error) { return ns, nil },
		}
	})
}
