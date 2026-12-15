package digest

import (
	"context"
	"time"

	"github.com/tkilb/para/internal/loader"
	"github.com/tkilb/para/internal/store"
)

// Import runs one whole import: it begins the folder (so the source is
// saved first), asks dg for the digest of the source, and finishes the
// folder. When the agent fails, the folder with its _source.md is kept: the
// returned Result then holds its path and an Action that undoes it, and the
// error is the agent's. A source that is only white space is ErrEmptySource
// and writes nothing.
func Import(ctx context.Context, s store.Store, now time.Time, kind store.Kind, dg Digester, src loader.Source) (Result, error) {
	f, err := Begin(s, now, kind, src)
	if err != nil {
		return Result{}, err
	}
	d, err := dg.Digest(ctx, storedText(src.Text))
	if err != nil {
		return Result{Rel: f.Rel, Action: f.Action(), KindMissing: kind == store.KindUnset}, err
	}
	return f.Finish(d)
}
