package linkedin

import (
	"context"
	"errors"
	"time"

	"github.com/go-rod/rod"
	"github.com/r1resume/r1resume-cli/internal/browser"
	"github.com/r1resume/r1resume-cli/internal/db"
)

const (
	searchTimeout = 30 * time.Second
	inspectSearch = `() => {
	const path = location.pathname
	const onLinkedIn = location.hostname === 'www.linkedin.com'
	const main = document.querySelector('main')
	const results = !!main && (!!main.querySelector('a[href*="/jobs/view/"], button[aria-label^="Dismiss"][aria-label$="job"], .jobs-search-results-list') || /\b\d[\d,+]* results\b|no (matching )?(jobs|results)|no jobs found/i.test(main.innerText))
	const search = /^\/jobs\/(search-results|search)\/?$/.test(path)
	return { ready: onLinkedIn && search && results }
}`
)

func (s *scraper) searchJobListings(ctx context.Context, params ScrapeJobListingsParams) (listings []db.ListJobListingsBySourceIDsRow, err error) {
	browser, err := browser.New(ctx, !params.Headed)
	if err != nil {
		return nil, err
	}

	defer func() {
		browserCloseErr := browser.Close()
		err = errors.Join(err, browserCloseErr)
	}()

	page, err := browser.NewPage()
	if err != nil {
		return nil, err
	}

	page = page.Context(ctx)

	defer func() {
		pageCloseErr := page.Close()
		err = errors.Join(err, pageCloseErr)
	}()

	err = page.Navigate(params.BuildSearchURL())
	if err != nil {
		return nil, err
	}

	err = requireSignedIn(page)
	if err != nil {
		return nil, err
	}

	err = waitForSearchResults(page)
	if err != nil {
		return nil, err
	}

	return s.scrapeJobListingFromPage(page, params.Limit)
}

func waitForSearchResults(page *rod.Page) error {
	ctx, cancel := context.WithTimeout(page.GetContext(), searchTimeout)
	defer cancel()

	ticker := time.NewTicker(750 * time.Millisecond)
	defer ticker.Stop()

	for {
		result, err := page.Eval(inspectSearch)
		if err == nil && result.Value.Get("ready").Bool() {
			return nil
		}

		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-ticker.C:
		}
	}
}
