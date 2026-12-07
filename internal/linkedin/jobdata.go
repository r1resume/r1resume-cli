package linkedin

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/r1resume/r1resume-cli/internal/db"
)

type jobListingData struct {
	SourceID               string `json:"source_id"`
	Title                  string `json:"title"`
	CompanyName            string `json:"company_name"`
	CompanySourceID        string `json:"company_source_id"`
	CompanyURL             string `json:"company_url"`
	CompanyIndustry        string `json:"company_industry"`
	CompanySizeText        string `json:"company_size_text"`
	CompanyLoaded          bool   `json:"company_loaded"`
	LocationText           string `json:"location_text"`
	WorkplaceType          string `json:"workplace_type"`
	EmploymentType         string `json:"employment_type"`
	PostedText             string `json:"posted_text"`
	IsReposted             bool   `json:"is_reposted"`
	IsPromoted             bool   `json:"is_promoted"`
	IsVerified             bool   `json:"is_verified"`
	ApplicantActivityText  string `json:"applicant_activity_text"`
	DescriptionText        string `json:"description_text"`
	CompensationText       string `json:"compensation_text"`
	ApplicationMethod      string `json:"application_method"`
	ApplicationButtonLabel string `json:"application_button_label"`
	ExternalURL            string `json:"external_url"`
}

func (j jobListingData) ToDBUpsertJobListingParams(companyID, scrapedAt string) (db.UpsertJobListingParams, error) {
	id, err := db.GenerateBase36ID()
	if err != nil {
		return db.UpsertJobListingParams{}, err
	}

	return db.UpsertJobListingParams{
		ID:                     id,
		SourceID:               j.SourceID,
		Url:                    "https://www.linkedin.com/jobs/view/" + j.SourceID + "/",
		ScrapedAt:              scrapedAt,
		Title:                  j.Title,
		CompanyID:              nullIfEmpty(companyID),
		LocationText:           nullIfEmpty(j.LocationText),
		WorkplaceType:          nullIfEmpty(j.WorkplaceType),
		EmploymentType:         nullIfEmpty(j.EmploymentType),
		PostedText:             nullIfEmpty(j.PostedText),
		IsReposted:             new(j.IsReposted),
		IsPromoted:             new(j.IsPromoted),
		IsVerified:             new(j.IsVerified),
		ApplicantActivityText:  nullIfEmpty(j.ApplicantActivityText),
		DescriptionText:        nullIfEmpty(j.DescriptionText),
		CompensationText:       nullIfEmpty(j.CompensationText),
		ApplicationMethod:      nullIfEmpty(j.ApplicationMethod),
		ApplicationButtonLabel: nullIfEmpty(j.ApplicationButtonLabel),
		ExternalUrl:            nullIfEmpty(j.ExternalURL),
	}, nil
}

func (j jobListingData) ToDBUpsertCompanyParams(scrapedAt string) (db.UpsertCompanyParams, error) {
	min, max := employeeBounds(j.CompanySizeText)
	id, err := db.GenerateBase36ID()
	if err != nil {
		return db.UpsertCompanyParams{}, err
	}

	return db.UpsertCompanyParams{
		ID:               id,
		SourceID:         j.CompanySourceID,
		Name:             j.CompanyName,
		Url:              nullIfEmpty(j.CompanyURL),
		Industry:         nullIfEmpty(j.CompanyIndustry),
		SizeText:         nullIfEmpty(j.CompanySizeText),
		EmployeeCountMin: min,
		EmployeeCountMax: max,
		ScrapedAt:        scrapedAt,
	}, nil
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

var employeeRange = regexp.MustCompile(`^([0-9,]+)(?:[-–]([0-9,]+)|(\+))? employees$`)

func employeeBounds(text string) (min, max *int64) {
	match := employeeRange.FindStringSubmatch(text)
	if match == nil {
		return min, max
	}

	n, err := strconv.ParseInt(strings.ReplaceAll(match[1], ",", ""), 10, 64)
	if err != nil {
		return min, max
	}

	min = &n
	if match[3] != "" {
		return min, max
	}

	if match[2] == "" {
		return min, min
	}

	n, err = strconv.ParseInt(strings.ReplaceAll(match[2], ",", ""), 10, 64)
	if err == nil && n >= *min {
		max = &n
	}

	return min, max
}
