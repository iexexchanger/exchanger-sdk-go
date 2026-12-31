package exchanger

import (
	"context"
	"iter"
	"maps"
	"net/url"
	"slices"
	"strconv"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Window selects the first numbered or cursor page. Leave it empty for
// server defaults. A nonempty Cursor selects cursor mode automatically.
// Use Mode "cursor" with no cursor to start a new traversal.
type Window struct {
	nonBody
	Mode    string
	Page    int
	Cursor  string
	PerPage int
}

// values rejects conflicting pagination controls and builds the parameters
// used by both one-page calls and lazy iterators. Omitted limits allow the
// installation to choose its default page size.
func (window Window) values() (url.Values, error) {
	if window.Mode != "" && window.Mode != "page" && window.Mode != "cursor" {
		return nil, validationError("pagination must be page or cursor")
	}
	if window.PerPage < 0 || window.PerPage > 100 || window.Page < 0 {
		return nil, validationError("invalid page number or page size")
	}
	if (window.Mode == "page" && window.Cursor != "") ||
		(window.Page > 0 && (window.Mode == "cursor" || window.Cursor != "")) {
		return nil, validationError("cannot combine cursor and page controls")
	}
	values := make(url.Values)
	if window.Mode != "" {
		values.Set("pagination", window.Mode)
	}
	if window.Cursor != "" {
		values.Set("cursor", window.Cursor)
		values.Set("pagination", "cursor")
	}
	if window.Page > 0 {
		values.Set("page", strconv.Itoa(window.Page))
	}
	if window.PerPage > 0 {
		values.Set("per_page", strconv.Itoa(window.PerPage))
	}
	return values, nil
}

// pages captures filters at construction and starts each iteration with
// private controls. It makes one attempt per position, yields at most one
// terminal error and never prefetches after a consumer stops.
func pages[T any](
	ctx context.Context,
	session *session,
	op operation.Definition,
	initial url.Values,
	queryErr error,
	maxPages int,
	check guard,
	options []Options,
) iter.Seq2[*Result[T], error] {
	controls := slices.Clone(options)
	return func(yield func(*Result[T], error) bool) {
		if queryErr != nil {
			yield(nil, queryErr)
			return
		}
		if maxPages < 1 {
			yield(nil, validationError("a positive page budget is required"))
			return
		}
		query := maps.Clone(initial)
		traversal := cursorTraversal{
			visited: map[string]bool{query.Get("cursor"): true},
			sort:    query.Get("sort"),
		}
		// Only a fresh traversal defaults to descending order. A resumed
		// cursor carries its own direction even when the caller omits sort.
		if traversal.sort == "" && !query.Has("cursor") {
			traversal.sort = "-id"
		}
		for range maxPages {
			if ctx == nil {
				yield(nil, validationError("a context is required"))
				return
			}
			if err := ctx.Err(); err != nil {
				yield(nil, err)
				return
			}
			result, err := perform[T](ctx, session, op, arguments{Query: query}, check, controls)
			if err != nil {
				yield(nil, err)
				return
			}
			more, err := advance(query, &traversal, result.Meta)
			if err != nil {
				yield(nil, err)
				return
			}
			if !yield(result, nil) || !more {
				return
			}
		}
	}
}

// cursorTraversal records progress within a single iterator invocation.
// Sort direction and visited cursors never leak into a concurrent traversal.
type cursorTraversal struct {
	visited map[string]bool
	sort    string
}

// advance verifies that the server answered the requested position before
// preparing the next one. Cursor values remain opaque. Repeated cursors,
// switched modes and skipped page numbers terminate the iterator.
func advance(query url.Values, traversal *cursorTraversal, meta Metadata) (bool, error) {
	pagination := meta.Pagination
	invalid := func() (bool, error) { return false, decodingError(meta, "invalid page continuation") }
	if pagination == nil || pagination.PerPage > 100 {
		return invalid()
	}
	if size := query.Get("per_page"); size != "" && strconv.Itoa(pagination.PerPage) != size {
		return invalid()
	}
	if query.Get("pagination") == "cursor" {
		if pagination.Mode != "cursor" || (traversal.sort != "" && traversal.sort != pagination.Sort[0]) {
			return invalid()
		}
		traversal.sort = pagination.Sort[0]
		position := ""
		if pagination.Cursor != nil {
			position = *pagination.Cursor
		}
		if position != query.Get("cursor") {
			return invalid()
		}
		if pagination.HasMore {
			if pagination.NextCursor == nil || traversal.visited[*pagination.NextCursor] {
				return invalid()
			}
			next := *pagination.NextCursor
			traversal.visited[next] = true
			query.Set("cursor", next)
		}
	} else {
		page, _ := strconv.Atoi(query.Get("page"))
		page = max(1, page)
		if pagination.Mode != "page" || pagination.CurrentPage == nil || pagination.LastPage == nil ||
			*pagination.CurrentPage != page || pagination.HasMore != (page < *pagination.LastPage) {
			return invalid()
		}
		if pagination.HasMore {
			query.Set("page", strconv.Itoa(page+1))
		}
	}
	query.Set("per_page", strconv.Itoa(pagination.PerPage))
	return pagination.HasMore, nil
}
