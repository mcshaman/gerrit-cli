package gerrit

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
)

// chainOptions are the query options RelationChain needs on every change.
var chainOptions = []string{"--current-patch-set", "--dependencies"}

// GetChangeWithDependencies looks up a change with its current patch set and the changes it
// depends on and is needed by.
func GetChangeWithDependencies(ctx context.Context, c Client, id string) (Change, error) {
	return findChange(ctx, c, id, chainOptions)
}

// Link is one change in a relation chain.
type Link struct {
	Change Change
	// Parent is the change this one is built on, when it belongs to a change; nil at the
	// bottom of the chain.
	Parent *Change
	// Outdated says why an open change needs a rebase, or is "" when it doesn't.
	Outdated string
	// ParentAbandoned is set when the change is built on an abandoned change, which Gerrit
	// won't rebase it from: it has to be moved onto its branch locally.
	ParentAbandoned bool
}

// Chain is a stack of changes built on each other, newest first, as the web UI's
// "Relation chain" shows it.
type Chain struct {
	Links []Link
	// Rebase lists the open changes to rebase, in order, to bring the chain up to date: each
	// outdated one, then every open change above it, bottom up, since rebasing a change
	// leaves the ones built on it outdated in turn. A change whose parent is abandoned isn't
	// in it, since Gerrit refuses to rebase that.
	Rebase []int
}

// RelationChain returns the chain ch belongs to. ch needs its dependencies
// (GetChangeWithDependencies). Changes built on an older patch set of a change aren't in
// its NeededBy, so the chain is put together from every open change on ch's branch, plus the
// closed change at the bottom, if any.
func RelationChain(ctx context.Context, c Client, ch Change) (Chain, error) {
	terms := []string{Term("project", ch.Project), Term("branch", ch.Branch), "status:open"}
	open, err := queryChanges(ctx, c, terms, chainOptions)
	if err != nil {
		return Chain{}, fmt.Errorf("relation chain of change %d: %w", ch.Number, err)
	}
	byNumber := map[int]Change{ch.Number: ch}
	children := map[int][]int{}
	for _, o := range open {
		if o.Number != ch.Number {
			byNumber[o.Number] = o
		}
	}
	for _, o := range byNumber {
		if o.Open && len(o.DependsOn) > 0 {
			parent := o.DependsOn[0].Number
			children[parent] = append(children[parent], o.Number)
		}
	}

	// Down: ch's ancestors, until one isn't open (or there are none).
	var below []int
	seen := map[int]bool{ch.Number: true}
	for cur := ch; cur.Open && len(cur.DependsOn) > 0; {
		number := cur.DependsOn[0].Number
		if seen[number] {
			break
		}
		seen[number] = true
		parent, ok := byNumber[number]
		if !ok {
			// Closed, so not in the query above.
			if parent, err = findChange(ctx, c, strconv.Itoa(number), chainOptions); err != nil {
				return Chain{}, fmt.Errorf("relation chain of change %d: %w", ch.Number, err)
			}
			byNumber[number] = parent
		}
		below = append(below, number)
		cur = parent
	}

	// Up: everything built on ch, each change's descendants above it.
	var above func(n int) []int
	above = func(n int) []int {
		var out []int
		kids := children[n]
		slices.SortFunc(kids, func(a, b int) int { return cmp.Compare(b, a) })
		for _, k := range kids {
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(append(out, above(k)...), k)
		}
		return out
	}
	order := append(append(above(ch.Number), ch.Number), below...)

	var chain Chain
	for _, n := range order {
		link := Link{Change: byNumber[n]}
		if deps := link.Change.DependsOn; len(deps) > 0 {
			if parent, ok := byNumber[deps[0].Number]; ok {
				link.Parent = &parent
			}
			link.Outdated = outdated(link.Change, deps[0], link.Parent)
			link.ParentAbandoned = link.Change.Open && link.Parent != nil && link.Parent.Status == "ABANDONED"
		}
		chain.Links = append(chain.Links, link)
	}
	chain.Rebase = rebaseOrder(chain.Links, children)
	return chain, nil
}

// outdated says why ch, built on dep, needs a rebase: "" when it doesn't.
func outdated(ch Change, dep Dependency, parent *Change) string {
	if !ch.Open {
		return ""
	}
	if parent != nil && parent.Status == "ABANDONED" {
		return fmt.Sprintf("built on change %d, which is abandoned", dep.Number)
	}
	if dep.IsCurrentPatchSet {
		return ""
	}
	if parent != nil && parent.CurrentPatchSet != nil && dep.PatchSet() != 0 {
		return fmt.Sprintf("built on patch set %d of change %d, which is now at %d",
			dep.PatchSet(), dep.Number, parent.CurrentPatchSet.Number)
	}
	return fmt.Sprintf("built on an old patch set of change %d", dep.Number)
}

// rebaseOrder is, bottom up, each outdated change in the chain and every change in the
// chain above it.
func rebaseOrder(links []Link, children map[int][]int) []int {
	inChain := map[int]bool{}
	for _, l := range links {
		inChain[l.Change.Number] = l.Change.Open
	}
	var order []int
	added := map[int]bool{}
	var up func(n int)
	up = func(n int) {
		if added[n] || !inChain[n] {
			return
		}
		added[n] = true
		order = append(order, n)
		kids := slices.Clone(children[n])
		slices.Sort(kids)
		for _, k := range kids {
			up(k)
		}
	}
	for i := len(links) - 1; i >= 0; i-- {
		if links[i].Outdated != "" && !links[i].ParentAbandoned {
			up(links[i].Change.Number)
		}
	}
	return order
}
