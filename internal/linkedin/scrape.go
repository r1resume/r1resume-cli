package linkedin

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-rod/rod"
	"github.com/r1resume/r1resume-cli/internal/db"
)

//go:embed scrape.js
var inspectJob string

const (
	extractJobDataTimeout = 20 * time.Second
	inspectCards          = `() => {
    const cards = Array.from(document.querySelectorAll('main [role="button"][componentkey^="job-card-component-ref-"]'));
    return cards.map(c => ({id: c.getAttribute('componentkey').replace('job-card-component-ref-', ''),
            title: c.querySelector('button[aria-label^="Dismiss"]')?.getAttribute('aria-label').replace(/^Dismiss /, '').replace(/ job$/, '') || ''}));
}`
)

var errNoJobCardsFound = errors.New("no job cards found, search layout may have changed")

func (s *scraper) scrapeJobListingFromPage(page *rod.Page, limit int) ([]db.ListJobListingsBySourceIDsRow, error) {
	jobCards, err := extractJobCards(page)
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	sourceIDs := make([]string, 0, len(jobCards))

	for _, card := range jobCards {
		if len(sourceIDs) == limit {
			break
		}

		if seen[card.ID] {
			continue
		}

		seen[card.ID] = true

		err := s.processJobCard(page, card)
		if err != nil {
			return nil, err
		}

		sourceIDs = append(sourceIDs, card.ID)
	}

	_, _ = fmt.Fprintf(s.output, "Stored %d listings in database.\n", len(sourceIDs))

	return s.queries.ListJobListingsBySourceIDs(page.GetContext(), sourceIDs)
}

type jobCard struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func extractJobCards(page *rod.Page) ([]jobCard, error) {
	cardsRaw, err := page.Eval(inspectCards)
	if err != nil {
		return nil, err
	}

	var jobCards []jobCard
	err = json.Unmarshal([]byte(cardsRaw.Value.JSON("", "")), &jobCards)
	if err != nil {
		return nil, err
	}

	if len(jobCards) == 0 {
		empty, err := page.Eval(`() => /no (matching )?(jobs|results)|no jobs found/i.test(document.querySelector('main')?.innerText || '')`)
		if err != nil {
			return []jobCard{}, err
		}

		if !empty.Value.Bool() {
			return []jobCard{}, errNoJobCardsFound
		}
	}

	return jobCards, nil
}

func (s *scraper) processJobCard(page *rod.Page, jobCard jobCard) error {
	data, err := extractJobListingData(page, jobCard.ID)
	if err != nil {
		return err
	}

	scrapedAt := time.Now().UTC().Format(time.RFC3339Nano)
	companyParams, err := data.ToDBUpsertCompanyParams(scrapedAt)
	if err != nil {
		return err
	}

	companyID, err := s.queries.UpsertCompany(page.GetContext(), companyParams)
	if err != nil {
		return err
	}

	jobParams, err := data.ToDBUpsertJobListingParams(companyID, scrapedAt)
	if err != nil {
		return err
	}

	err = s.queries.UpsertJobListing(page.GetContext(), jobParams)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(s.output, "Stored job: %s, %s.\n", data.Title, data.CompanyName)

	return nil
}

func extractJobListingData(page *rod.Page, id string) (jobListingData, error) {
	ctx, cancel := context.WithTimeout(page.GetContext(), extractJobDataTimeout)
	defer cancel()

	_, err := page.Eval(`id => {
        const card = document.querySelector('main [role="button"][componentkey="job-card-component-ref-' + id + '"]');
        if (!card) throw new Error('Job card disappeared');
        card.scrollIntoView({block:'nearest'}); card.click();
    }`, id)
	if err != nil {
		return jobListingData{}, err
	}

	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()

	for {
		value, err := page.Eval(inspectJob, id)
		if err == nil && !value.Value.Nil() {
			var data jobListingData
			err := json.Unmarshal([]byte(value.Value.JSON("", "")), &data)
			if err != nil {
				return jobListingData{}, err
			}
			if data.CompanyLoaded &&
				data.Title != "" &&
				data.CompanyName != "" &&
				data.CompanySourceID != "" &&
				data.CompanyURL != "" &&
				data.DescriptionText != "" {
				return data, nil
			}
		}

		select {
		case <-ctx.Done():
			return jobListingData{}, fmt.Errorf("timed out loading job %q: %w", id, context.Cause(ctx))
		case <-ticker.C:
		}
	}
}
