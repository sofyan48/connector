package main

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/sofyan48/connector/mod/dynamicproxy/scanprotect"
	"github.com/sofyan48/connector/mod/utils"
)

func TestPaginateBans(t *testing.T) {
	bans := []scanprotect.Ban{{Source: "198.51.100.1", Reason: "Office", Manual: true}}
	for i := 1; i <= 44; i++ {
		bans = append(bans, scanprotect.Ban{
			Source:  fmt.Sprintf("203.0.113.%d", i),
			Reason:  "Trap paths",
			Expires: time.Now().Add(time.Hour),
			Manual:  i > 40,
		})
	}

	tests := []struct {
		name   string
		query  utils.PageQuery
		items  int
		total  int
		page   int
		pages  int
		source string
	}{
		{"first page", utils.PageQuery{Page: 1, PageSize: 20}, 20, 45, 1, 3, "198.51.100.1"},
		{"last page", utils.PageQuery{Page: 3, PageSize: 20}, 5, 45, 3, 3, "203.0.113.40"},
		{"page that no longer exists", utils.PageQuery{Page: 9, PageSize: 20}, 5, 45, 3, 3, "203.0.113.40"},
		{"address", utils.PageQuery{Page: 1, PageSize: 20, Search: "198.51"}, 1, 1, 1, 1, "198.51.100.1"},
		{"reason", utils.PageQuery{Page: 2, PageSize: 20, Search: "trap"}, 20, 44, 2, 3, "203.0.113.21"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			js, err := json.Marshal(paginateBans(bans, test.query))
			if err != nil {
				t.Fatal(err)
			}
			// As the admin panel reads it
			var got struct {
				Items                        []scanprotect.Ban
				Total, Page, Pages           int
				Automatic, Manual, Permanent int
			}
			if err := json.Unmarshal(js, &got); err != nil {
				t.Fatal(err)
			}
			if len(got.Items) != test.items || got.Total != test.total || got.Page != test.page || got.Pages != test.pages {
				t.Fatalf("got %d of %d items on page %d of %d", len(got.Items), got.Total, got.Page, got.Pages)
			}
			if got.Items[0].Source != test.source {
				t.Errorf("first is %s, want %s", got.Items[0].Source, test.source)
			}
			// A search must not change the counts
			if got.Automatic != 40 || got.Manual != 5 || got.Permanent != 1 {
				t.Errorf("got %d automatic, %d manual and %d permanent bans", got.Automatic, got.Manual, got.Permanent)
			}
		})
	}
}
