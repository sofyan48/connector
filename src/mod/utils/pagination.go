package utils

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
)

/*
	Pagination

	Search and pagination of lists, so that a client only loads the entries it shows
*/

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

type PageQuery struct {
	Page     int
	PageSize int
	Search   string
}

type Page[T any] struct {
	Items    []T
	Total    int //Number of entries on all pages
	Page     int
	Pages    int
	PageSize int
}

// ParsePageQuery reads the page, pageSize and search parameters of a GET or POST request.
// paged is false if the request has no page, which means that the client wants all entries.
func ParsePageQuery(r *http.Request) (query PageQuery, paged bool, err error) {
	page, err := PostPara(r, "page")
	if err != nil {
		return query, false, nil
	}

	query.Page, err = strconv.Atoi(page)
	if err != nil || query.Page < 1 {
		return query, true, errors.New("page must be a number from 1")
	}

	query.PageSize = DefaultPageSize
	if pageSize, err := PostPara(r, "pageSize"); err == nil {
		query.PageSize, err = strconv.Atoi(pageSize)
		if err != nil || query.PageSize < 1 || query.PageSize > MaxPageSize {
			return query, true, errors.New("pageSize must be a number from 1 to " + strconv.Itoa(MaxPageSize))
		}
	}

	search, _ := PostPara(r, "search")
	query.Search = strings.ToLower(strings.TrimSpace(search))
	return query, true, nil
}

// Matches reports if one of the texts contains the search text, ignoring case
func (q PageQuery) Matches(texts ...string) bool {
	if q.Search == "" {
		return true
	}
	for _, text := range texts {
		if strings.Contains(strings.ToLower(text), q.Search) {
			return true
		}
	}
	return false
}

// Paginate returns one page of the items for which keep is true. They must be in a fixed order.
// A page after the last one returns the last one, e.g. after its only entry was deleted.
func Paginate[T any](items []T, query PageQuery, keep func(item T) bool) Page[T] {
	matching := []T{}
	for _, item := range items {
		if keep(item) {
			matching = append(matching, item)
		}
	}

	total := len(matching)
	pages := max((total+query.PageSize-1)/query.PageSize, 1)
	page := min(query.Page, pages)
	start := (page - 1) * query.PageSize
	return Page[T]{
		Items:    matching[start:min(start+query.PageSize, total)],
		Total:    total,
		Page:     page,
		Pages:    pages,
		PageSize: query.PageSize,
	}
}
