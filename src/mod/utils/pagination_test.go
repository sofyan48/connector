package utils

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestPaginate(t *testing.T) {
	numbers := func(count int) []int {
		items := []int{}
		for i := 1; i <= count; i++ {
			items = append(items, i)
		}
		return items
	}
	all := func(int) bool { return true }
	even := func(i int) bool { return i%2 == 0 }

	tests := []struct {
		name  string
		items []int
		page  int
		keep  func(int) bool
		want  Page[int]
	}{
		{"first page", numbers(5), 1, all, Page[int]{Items: []int{1, 2}, Total: 5, Page: 1, Pages: 3}},
		{"last page", numbers(5), 3, all, Page[int]{Items: []int{5}, Total: 5, Page: 3, Pages: 3}},
		{"full last page", numbers(4), 2, all, Page[int]{Items: []int{3, 4}, Total: 4, Page: 2, Pages: 2}},
		{"after the last page", numbers(4), 3, all, Page[int]{Items: []int{3, 4}, Total: 4, Page: 2, Pages: 2}},
		{"filter", numbers(6), 2, even, Page[int]{Items: []int{6}, Total: 3, Page: 2, Pages: 2}},
		{"empty", nil, 1, all, Page[int]{Items: []int{}, Total: 0, Page: 1, Pages: 1}},
	}
	for _, test := range tests {
		got := Paginate(test.items, PageQuery{Page: test.page, PageSize: 2}, test.keep)
		if got.Items == nil || !slices.Equal(got.Items, test.want.Items) || got.Total != test.want.Total || got.Page != test.want.Page || got.Pages != test.want.Pages {
			t.Errorf("%s: got %+v, want %+v", test.name, got, test.want)
		}
	}
}

func TestParsePageQuery(t *testing.T) {
	tests := []struct {
		query   string
		paged   bool
		invalid bool
		want    PageQuery
	}{
		{"type=host", false, false, PageQuery{}},
		{"page=2", true, false, PageQuery{Page: 2, PageSize: DefaultPageSize}},
		{"page=2&pageSize=100&search=+Foo", true, false, PageQuery{Page: 2, PageSize: 100, Search: "foo"}},
		{"page=0", true, true, PageQuery{}},
		{"page=x", true, true, PageQuery{}},
		{"page=1&pageSize=0", true, true, PageQuery{}},
		{"page=1&pageSize=101", true, true, PageQuery{}},
	}
	for _, test := range tests {
		post := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.query))
		post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, request := range []*http.Request{post, httptest.NewRequest(http.MethodGet, "/?"+test.query, nil)} {
			got, paged, err := ParsePageQuery(request)
			if paged != test.paged || (err != nil) != test.invalid {
				t.Errorf("%s %s: got paged %t, error %v", request.Method, test.query, paged, err)
			}
			if !test.invalid && got != test.want {
				t.Errorf("%s %s: got %+v, want %+v", request.Method, test.query, got, test.want)
			}
		}
	}
}

func TestPageQueryMatches(t *testing.T) {
	query := PageQuery{Search: "foo"}
	if !query.Matches("bar", "a FOO b") || query.Matches("bar") || !(PageQuery{}).Matches() {
		t.Error("search must find a part of any text, ignoring case, and an empty search everything")
	}
}
