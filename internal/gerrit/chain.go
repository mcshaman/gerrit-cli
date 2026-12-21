package gerrit

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// chainOptions are the query options RelationChain needs on every change.
var chainOptions = []string{currentPatchSet, "--dependencies"}

// GetChangeWithDependencies looks up a change with its current patch set and the changes it
// depends on and is needed by.
func GetChangeWithDependencies(ctx context.Context, c Client, id string) (Change, error) {
	return findChange(ctx, c, id, chainOptions)
}

// The web UI's words for a change in a relation chain, as its "Relation chain" section
// shows them next to each change, seen from the change the chain was asked for.
const (
	StateMerged           = "Merged"
	StateMergedNotCurrent = "Merged, not current"
	StateAbandoned        = "Abandoned"
	// StateAbandonedNotCurrent and StateNotCurrent: the chain is built on a patch set of the
	// change that has since been replaced.
	StateAbandonedNotCurrent = "Abandoned, not current"
	StateNotCurrent          = "Not current"
	// StateIndirect is a change built on a patch set the chain isn't made of, such as an older
	// one of a change in it.
	StateIndirect    = "Indirect relation"
	StateWIP         = "WIP"
	StateSubmittable = "Submittable"
	// StateActive is an open change with nothing else to say about it. The web UI shows
	// nothing for it.
	StateActive = "Active"
)

// Link is one change in a relation chain.
type Link struct {
	Change Change
	// Parent is the change this one is built on, when it is in the chain; nil at the bottom.
	Parent *Change
	// InLine is set on the change the chain was asked for and the ones it is built on, down
	// to the branch; the rest of the chain branches off them.
	InLine bool
	// PatchSet is the patch set of the change the chain is made of: for a change the asked-for
	// one is built on, the patch set the change above it in the line is built on; otherwise
	// its current one.
	PatchSet int
	// State is the web UI's word for the change (StateMerged and the rest).
	State string
	// Outdated says why an open change needs a rebase, or is "" when it doesn't.
	Outdated string
	// ParentAbandoned is set when the change is built on an abandoned change, which Gerrit
	// won't rebase it from: it has to be moved onto its branch locally.
	ParentAbandoned bool
}

// Chain is the changes built on each other that a change belongs to: the ones it is built on
// down to its branch, and every open change built on it or on an open one of those, or on an
// older patch set of the closed change at the bottom.
type Chain struct {
	Branch string
	// Links are in the order of a graph drawn newest first, down to the branch: every change
	// comes after the ones built on it. Of the changes built on the same one, the one in the
	// line, or else the newest, comes first, with the changes built on it right after it.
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
// closed change at the bottom, if any. Whether each open change merges comes from rest, a
// request per change, when it isn't nil; otherwise from an is:mergeable search, when the
// server supports that.
func RelationChain(ctx context.Context, c Client, rest REST, ch Change) (Chain, error) {
	byNumber, err := branchChanges(ctx, c, ch, rest == nil)
	if err != nil {
		return Chain{}, fmt.Errorf("relation chain of change %d: %w", ch.Number, err)
	}
	children := map[int][]int{}
	for n, o := range byNumber {
		if o.Open && len(o.DependsOn) > 0 {
			parent := o.DependsOn[0].Number
			children[parent] = append(children[parent], n)
		}
	}
	line, err := lineOf(ctx, c, ch, byNumber)
	if err != nil {
		return Chain{}, fmt.Errorf("relation chain of change %d: %w", ch.Number, err)
	}
	inLine := map[int]bool{}
	for _, n := range line {
		inLine[n] = true
	}
	// The patch set of each change the chain is made of, for one in the line below ch: the
	// one the change above it is built on.
	revision := map[int]Dependency{}
	for i := 1; i < len(line); i++ {
		revision[line[i]] = byNumber[line[i-1]].DependsOn[0]
	}

	order := drawOrder(line, children, byNumber, inLine)
	inChain := map[int]bool{}
	for _, n := range order {
		inChain[n] = true
	}
	if rest != nil {
		if err := restMergeable(ctx, rest, order, byNumber); err != nil {
			return Chain{}, fmt.Errorf("relation chain of change %d: %w", ch.Number, err)
		}
	}
	// Whether a change is built on the patch sets the chain is made of, parents first.
	connected := map[int]bool{}
	chain := Chain{Branch: ch.Branch, Links: make([]Link, len(order))}
	for i := len(order) - 1; i >= 0; i-- {
		n := order[i]
		link := Link{Change: byNumber[n], InLine: inLine[n], PatchSet: patchSetOf(byNumber[n])}
		notCurrent := false
		if dep, ok := revision[n]; ok {
			link.PatchSet = cmp.Or(dep.PatchSet(), link.PatchSet)
			notCurrent = !dep.IsCurrentPatchSet
		}
		connected[n] = inLine[n]
		if deps := link.Change.DependsOn; len(deps) > 0 {
			if parent, ok := byNumber[deps[0].Number]; ok && inChain[parent.Number] {
				link.Parent = &parent
				if !inLine[n] {
					connected[n] = connected[parent.Number] && builtOnChain(deps[0], revision, parent.Number)
				}
			}
			link.Outdated = outdated(link.Change, deps[0], link.Parent)
			link.ParentAbandoned = link.Change.Open && link.Parent != nil && link.Parent.Status == statusAbandoned
		}
		if len(link.Change.DependsOn) == 0 {
			link.Outdated = conflict(link.Change)
		}
		link.State = state(link.Change, notCurrent, connected[n])
		chain.Links[i] = link
	}
	chain.Rebase = rebaseOrder(chain.Links, children)
	return chain, nil
}

// branchChanges returns ch and every open change on its branch, by number, each marked if
// it can be submitted and, with searchMergeable when the server supports is:mergeable,
// whether it merges. Both come from searches alongside the main query, as the SSH query's
// submit records ignore submit requirements and it says nothing about conflicts.
func branchChanges(ctx context.Context, c Client, ch Change, searchMergeable bool) (map[int]Change, error) {
	terms := []string{Term("project", ch.Project), Term("branch", ch.Branch), "status:open"}
	var (
		wg             sync.WaitGroup
		submittable    []Change
		submittableErr error
		mergeable      []Change
		mergeableErr   error
	)
	wg.Go(func() {
		submittable, submittableErr = queryChanges(ctx, c, append(slices.Clone(terms), "is:submittable"), nil)
	})
	if searchMergeable {
		wg.Go(func() {
			mergeable, mergeableErr = queryChanges(ctx, c, append(slices.Clone(terms), "is:mergeable"), nil)
		})
	}
	open, err := queryChanges(ctx, c, terms, chainOptions)
	wg.Wait()
	if err != nil {
		return nil, err
	}
	if submittableErr != nil {
		return nil, submittableErr
	}
	ready := map[int]bool{}
	for _, s := range submittable {
		ready[s.Number] = true
	}
	byNumber := map[int]Change{ch.Number: ch}
	for _, o := range open {
		if o.Number != ch.Number {
			byNumber[o.Number] = o
		}
	}
	changes := slices.Collect(maps.Values(byNumber))
	if searchMergeable {
		if err := markMergeable(changes, mergeable, mergeableErr); err != nil {
			return nil, err
		}
	}
	for _, o := range changes {
		o.Submittable = ready[o.Number]
		byNumber[o.Number] = o
	}
	return byNumber, nil
}

// maxRequests is how many REST requests restMergeable makes at once.
const maxRequests = 8

// restMergeable sets Mergeable on each open change in numbers, asking rest.
func restMergeable(ctx context.Context, rest REST, numbers []int, byNumber map[int]Change) error {
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)
	open := slices.DeleteFunc(slices.Clone(numbers), func(n int) bool { return !byNumber[n].Open })
	slots := make(chan struct{}, maxRequests)
	for _, n := range open {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			merges, err := Mergeable(ctx, rest, n)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				firstErr = cmp.Or(firstErr, err)
				return
			}
			o := byNumber[n]
			o.Mergeable = &merges
			byNumber[n] = o
		})
	}
	wg.Wait()
	return firstErr
}

// lineOf returns ch and the changes it is built on, down to the first one that isn't open,
// adding the closed one to byNumber.
func lineOf(ctx context.Context, c Client, ch Change, byNumber map[int]Change) ([]int, error) {
	line := []int{ch.Number}
	for cur := ch; cur.Open && len(cur.DependsOn) > 0; {
		number := cur.DependsOn[0].Number
		if slices.Contains(line, number) {
			break
		}
		parent, ok := byNumber[number]
		if !ok {
			// Closed, so not among the open changes.
			var err error
			if parent, err = findChange(ctx, c, strconv.Itoa(number), chainOptions); err != nil {
				return nil, err
			}
			byNumber[number] = parent
		}
		line = append(line, number)
		cur = parent
	}
	return line, nil
}

// drawOrder is the changes of the chain made of line (the asked-for change first) and the
// open changes built on its changes, in Chain.Links' order.
func drawOrder(line []int, children map[int][]int, byNumber map[int]Change, inLine map[int]bool) []int {
	bottom := line[len(line)-1]
	var order []int
	seen := map[int]bool{}
	var walk func(n int)
	walk = func(n int) {
		seen[n] = true
		kids := slices.DeleteFunc(slices.Clone(children[n]), func(k int) bool {
			// The other changes on its merged or abandoned patch set of a closed change at the
			// bottom are other chains; the ones on an older patch set were built on it while
			// it was open, in this chain.
			return n == bottom && n != line[0] && !byNumber[n].Open && !inLine[k] &&
				byNumber[k].DependsOn[0].IsCurrentPatchSet
		})
		slices.SortFunc(kids, func(a, b int) int {
			if inLine[a] != inLine[b] {
				if inLine[a] {
					return -1
				}
				return 1
			}
			return cmp.Compare(b, a)
		})
		for _, k := range kids {
			if !seen[k] {
				walk(k)
			}
		}
		order = append(order, n)
	}
	walk(bottom)
	return order
}

// builtOnChain reports whether dep, what a change is built on, is the patch set of parent
// the chain is made of: the one in revision for a change in the line below the asked-for
// one, otherwise its current one.
func builtOnChain(dep Dependency, revision map[int]Dependency, parent int) bool {
	if r, ok := revision[parent]; ok {
		if dep.Revision != "" && r.Revision != "" {
			return dep.Revision == r.Revision
		}
		return dep.PatchSet() == r.PatchSet()
	}
	return dep.IsCurrentPatchSet
}

func patchSetOf(ch Change) int {
	if ch.CurrentPatchSet == nil {
		return 0
	}
	return ch.CurrentPatchSet.Number
}

// state is the web UI's word for ch in a chain. notCurrent says the chain is built on an
// older patch set of ch; connected, that ch is built on the patch sets the chain is made of.
func state(ch Change, notCurrent, connected bool) string {
	switch {
	case ch.Status == statusMerged && notCurrent:
		return StateMergedNotCurrent
	case ch.Status == statusMerged:
		return StateMerged
	case ch.Status == statusAbandoned && notCurrent:
		return StateAbandonedNotCurrent
	case ch.Status == statusAbandoned:
		return StateAbandoned
	case notCurrent:
		return StateNotCurrent
	case !connected:
		return StateIndirect
	case ch.WIP:
		return StateWIP
	case ch.Submittable:
		return StateSubmittable
	default:
		return StateActive
	}
}

// conflict says that ch needs a rebase because it conflicts with its branch, or is "" when
// it doesn't or that isn't known.
func conflict(ch Change) string {
	if ch.Mergeable != nil && !*ch.Mergeable {
		return "conflicts with branch " + ch.Branch
	}
	return ""
}

// outdated says why ch, built on dep, needs a rebase: "" when it doesn't.
func outdated(ch Change, dep Dependency, parent *Change) string {
	if !ch.Open {
		return ""
	}
	if parent != nil && parent.Status == statusAbandoned {
		return fmt.Sprintf("built on change %d, which is abandoned", dep.Number)
	}
	if dep.IsCurrentPatchSet {
		return conflict(ch)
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

// OwnedBy returns which of the changes numbers owner owns. owner is an account as the owner:
// search operator takes it: self, a username, an email address or a name.
func OwnedBy(ctx context.Context, c Client, owner string, numbers []int) (map[int]bool, error) {
	owned := map[int]bool{}
	for batch := range slices.Chunk(numbers, maxPerRequest) {
		terms := make([]string, len(batch))
		for i, n := range batch {
			terms[i] = "change:" + strconv.Itoa(n)
		}
		found, err := queryChanges(ctx, c, []string{"(", strings.Join(terms, " OR "), ")", Term("owner", owner)}, nil)
		if err != nil {
			return nil, fmt.Errorf("find the changes %s owns: %w", owner, err)
		}
		for _, ch := range found {
			owned[ch.Number] = true
		}
	}
	return owned, nil
}

// Only is the chain with only the changes keep picks and the ones they are built on, plus
// every change in the line, which the rest of the chain branches off. Rebase keeps the
// changes left, in order.
func (chain Chain) Only(keep func(Link) bool) Chain {
	kept := map[int]bool{}
	// Links come after the changes built on them, so a change's are decided before it is.
	for _, l := range chain.Links {
		n := l.Change.Number
		kept[n] = kept[n] || l.InLine || keep(l)
		if kept[n] && l.Parent != nil {
			kept[l.Parent.Number] = true
		}
	}
	out := Chain{Branch: chain.Branch}
	for _, l := range chain.Links {
		if kept[l.Change.Number] {
			out.Links = append(out.Links, l)
		}
	}
	for _, n := range chain.Rebase {
		if kept[n] {
			out.Rebase = append(out.Rebase, n)
		}
	}
	return out
}
