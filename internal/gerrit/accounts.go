package gerrit

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// accountPage is how many changes one query asks for: Gerrit's default limit for users.
const accountPage = 500

// RecentAccounts returns the owners and reviewers of changes updated within the last
// days, looking at up to maxChanges changes. Gerrit's SSH commands can't list accounts, so
// recent activity is the best list of people a user is likely to search for.
func RecentAccounts(ctx context.Context, c Client, days, maxChanges int) ([]Account, error) {
	seen := map[string]Account{}
	add := func(a Account) {
		key := a.Key()
		if key == "" {
			return
		}
		if old, ok := seen[key]; !ok || old.Name == "" {
			seen[key] = a
		}
	}
	for start := 0; start < maxChanges; start += accountPage {
		limit := min(accountPage, maxChanges-start)
		out, err := c.Run(ctx, "query", "--format=JSON", "--all-reviewers", "--start", strconv.Itoa(start),
			"--", "-age:"+strconv.Itoa(days)+"d", "limit:"+strconv.Itoa(limit))
		if err != nil {
			return nil, fmt.Errorf("list recent accounts: %w", err)
		}
		changes, err := parseQuery(out)
		if err != nil {
			return nil, fmt.Errorf("list recent accounts: %w", err)
		}
		for _, ch := range changes {
			add(ch.Owner)
			for _, r := range ch.AllReviewers {
				add(r)
			}
		}
		if len(changes) < limit {
			break
		}
	}
	accounts := make([]Account, 0, len(seen))
	for _, a := range seen {
		accounts = append(accounts, a)
	}
	slices.SortFunc(accounts, func(a, b Account) int { return strings.Compare(a.Key(), b.Key()) })
	return accounts, nil
}

// Key is how searches refer to the account: its username, else its email.
func (a Account) Key() string {
	if a.Username != "" {
		return a.Username
	}
	return a.Email
}
