package kind

import (
	"context"
	"fmt"
	"time"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
)

// checkOrder checks the creationOrder relation of design §4.4 against the
// timestamps the server gave: equal inside a group, strictly increasing
// between groups. Every HTTPRoute of a case with creationOrder is in a group.
func checkOrder(groups [][]rc.ObjectRef, created map[rc.ObjectRef]time.Time) error {
	var prev time.Time
	for i, g := range groups {
		var first time.Time
		for j, ref := range g {
			t, ok := created[ref]
			if !ok {
				return fmt.Errorf("%w: no timestamp for HTTPRoute %s", errMismatch, ref)
			}
			if j == 0 {
				first = t
			} else if !t.Equal(first) {
				return fmt.Errorf("%w: group %d: %s at %s, %s at %s", errMismatch, i,
					g[0], first.Format(time.RFC3339), ref, t.Format(time.RFC3339))
			}
		}
		if i > 0 && !first.After(prev) {
			return fmt.Errorf("%w: group %d at %s is not after group %d at %s", errMismatch,
				i, first.Format(time.RFC3339), i-1, prev.Format(time.RFC3339))
		}
		prev = first
	}
	return nil
}

// sleepToNextSecond waits until just after the next whole second.
func sleepToNextSecond(ctx context.Context) error {
	now := time.Now()
	d := now.Truncate(time.Second).Add(time.Second + 20*time.Millisecond).Sub(now)
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// routeGroups returns the creationOrder groups as HTTPRoute refs. The loader
// accepts only HTTPRoute entries in v1alpha1; a new kind needs its own writes here.
func routeGroups(groups [][]rc.KindRef) [][]rc.ObjectRef {
	out := make([][]rc.ObjectRef, len(groups))
	for i, g := range groups {
		for _, r := range g {
			out[i] = append(out[i], r.ObjectRef)
		}
	}
	return out
}
