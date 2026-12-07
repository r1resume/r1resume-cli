// Package db provides SQLite connections and sqlc-generated queries.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/r1resume/r1resume-cli/migrations"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite3"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "modernc.org/sqlite"
)

const DefaultDBPath = ".r1r/database.db"

func Init(options ...option) (*sql.DB, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	cfg := &config{Path: filepath.Join(home, DefaultDBPath)}

	for _, option := range options {
		option(cfg)
	}

	err = os.MkdirAll(filepath.Dir(cfg.Path), 0o755)
	if err != nil {
		return nil, err
	}

	pool, err := sql.Open("sqlite", cfg.Path)
	if err != nil {
		return nil, err
	}
	// SQLite foreign-key enforcement is connection-local; use one connection so
	// the pragma configured during migration also applies to application queries.
	pool.SetMaxOpenConns(1)

	err = migrateDB(pool)
	if err != nil {
		return nil, errors.Join(err, pool.Close())
	}

	return pool, nil
}

func migrateDB(pool *sql.DB) (err error) {
	err = pool.Ping()
	if err != nil {
		return err
	}

	_, err = pool.Exec("PRAGMA foreign_keys = ON; PRAGMA busy_timeout = 5000;")
	if err != nil {
		return err
	}

	source, err := iofs.New(migrations.Files, ".")
	if err != nil {
		return err
	}

	defer func() {
		err = source.Close()
	}()

	driver, err := sqlite3.WithInstance(pool, &sqlite3.Config{})
	if err != nil {
		return err
	}

	runner, err := migrate.NewWithInstance("iofs", source, "sqlite3", driver)
	if err != nil {
		return err
	}

	err = runner.Up()
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}

	return nil
}

func (l *ListJobListingsRow) ToListJobListingsBySourceIDsRow() ListJobListingsBySourceIDsRow {
	return ListJobListingsBySourceIDsRow{
		ID:           l.ID,
		Title:        l.Title,
		CompanyName:  l.CompanyName,
		LocationText: l.LocationText,
		IsTailored:   l.IsTailored,
	}
}

func (l ListJobListingsBySourceIDsRow) String() string {
	title := l.Title
	if title == "" {
		title = "Untitled job"
	}
	status := "Not tailored"
	if l.IsTailored {
		status = "Tailored"
	}

	return fmt.Sprintf(
		"%s\n   Company: %s\n   Location: %s\n   Status: %s\n   ID: %s",
		title,
		displayValue(l.CompanyName, "-"),
		displayValue(l.LocationText, "-"),
		status,
		l.ID,
	)
}

func displayValue(value *string, fallback string) string {
	if value == nil || *value == "" {
		return fallback
	}
	return *value
}

func (l GetJobListingRow) String() string {
	title := l.Title
	if title == "" {
		title = "Untitled job"
	}

	var output strings.Builder
	fmt.Fprintln(&output, title)
	fmt.Fprintf(&output, "Company: %s\n", displayValue(l.CompanyName, "-"))
	fmt.Fprintf(&output, "ID: %s\n", displayString(l.ID, "-"))
	fmt.Fprintf(&output, "Source: %s\n", displayString(l.Source, "-"))
	fmt.Fprintf(&output, "Source ID: %s\n", displayString(l.SourceID, "-"))
	fmt.Fprintf(&output, "Location: %s\n", displayValue(l.LocationText, "-"))
	fmt.Fprintf(&output, "Workplace: %s\n", displayValue(l.WorkplaceType, "-"))
	fmt.Fprintf(&output, "Employment: %s\n", displayValue(l.EmploymentType, "-"))
	fmt.Fprintf(&output, "Posted: %s\n", displayValue(l.PostedText, "-"))
	fmt.Fprintf(&output, "Compensation: %s\n", displayValue(l.CompensationText, "-"))
	fmt.Fprintf(&output, "Application: %s\n", displayValue(l.ApplicationMethod, "-"))
	fmt.Fprintf(&output, "Application label: %s\n", displayValue(l.ApplicationButtonLabel, "-"))
	fmt.Fprintf(&output, "Applicants: %s\n", displayValue(l.ApplicantActivityText, "-"))
	fmt.Fprintf(&output, "Reposted: %s\n", displayBool(l.IsReposted))
	fmt.Fprintf(&output, "Promoted: %s\n", displayBool(l.IsPromoted))
	fmt.Fprintf(&output, "Verified: %s\n", displayBool(l.IsVerified))
	fmt.Fprintf(&output, "Scraped: %s\n", displayString(l.ScrapedAt, "-"))
	fmt.Fprintf(&output, "Applied: %s\n", displayTime(l.AppliedAt))
	fmt.Fprintf(&output, "Tailor status: %s\n", tailoredStatus(l.IsTailored))

	if l.DescriptionText != nil && *l.DescriptionText != "" {
		fmt.Fprintf(&output, "\nDescription:\n%s\n", *l.DescriptionText)
	}
	if l.CompanyIndustry != nil || l.CompanySizeText != nil || l.CompanyEmployeeCountMin != nil || l.CompanyEmployeeCountMax != nil {
		fmt.Fprintln(&output, "\nCompany details:")
		fmt.Fprintf(&output, "Industry: %s\n", displayValue(l.CompanyIndustry, "-"))
		fmt.Fprintf(&output, "Company size: %s\n", displayValue(l.CompanySizeText, "-"))
		fmt.Fprintf(&output, "Employees: %s\n", displayEmployeeRange(l.CompanyEmployeeCountMin, l.CompanyEmployeeCountMax))
	}
	if l.Url != "" {
		fmt.Fprintf(&output, "\nListing URL: %s\n", l.Url)
	}
	if l.ExternalUrl != nil && *l.ExternalUrl != "" {
		fmt.Fprintf(&output, "External URL: %s\n", *l.ExternalUrl)
	}

	return strings.TrimRight(output.String(), "\n")
}

func tailoredStatus(isTailored bool) string {
	if isTailored {
		return "Tailored"
	}
	return "Not tailored"
}

func displayString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func displayBool(value *bool) string {
	if value == nil {
		return "-"
	}
	if *value {
		return "Yes"
	}
	return "No"
}

func displayTime(value *time.Time) string {
	if value == nil {
		return "-"
	}
	return value.Format(time.RFC3339)
}

func displayEmployeeRange(min, max *int64) string {
	if min == nil && max == nil {
		return "-"
	}
	if min == nil {
		return fmt.Sprintf("Up to %d", *max)
	}
	if max == nil {
		return fmt.Sprintf("%d+", *min)
	}
	if *min == *max {
		return fmt.Sprintf("%d", *min)
	}
	return fmt.Sprintf("%d-%d", *min, *max)
}

func (s *Screenshot) ToTempDirFile() (string, error) {
	filename := "screenshot.png"
	if s.Filename != nil && *s.Filename != "" {
		filename = filepath.Base(*s.Filename)
	}

	return writeTempDirFile(s.JobListingID, filename, s.ImageData)
}

func (r *Resume) ToTempDirFiles() ([]string, error) {
	jsonPath, err := writeTempDirFile(r.JobListingID, "resume.json", []byte(r.ResumeJson))
	if err != nil {
		return nil, err
	}

	pdfPath, err := writeTempDirFile(r.JobListingID, "resume.pdf", r.ResumePdf)
	if err != nil {
		return nil, errors.Join(err, os.Remove(jsonPath))
	}

	return []string{jsonPath, pdfPath}, nil
}

func (c *CoverLetter) ToTempDirFiles() ([]string, error) {
	textPath, err := writeTempDirFile(c.JobListingID, "cover-letter.txt", []byte(c.CoverLetterText))
	if err != nil {
		return nil, err
	}

	pdfPath, err := writeTempDirFile(c.JobListingID, "cover-letter.pdf", c.CoverLetterPdf)
	if err != nil {
		return nil, errors.Join(err, os.Remove(textPath))
	}

	return []string{textPath, pdfPath}, nil
}

func writeTempDirFile(jobListingID, filename string, data []byte) (string, error) {
	if jobListingID == "" || jobListingID == "." || jobListingID == ".." || filepath.Base(jobListingID) != jobListingID {
		return "", errors.New("invalid job listing ID for temporary directory")
	}

	if filename == "" || filename == "." || filename == ".." || filepath.Base(filename) != filename {
		return "", errors.New("invalid filename for temporary directory")
	}

	dir := filepath.Join(os.TempDir(), "r1r", jobListingID)
	err := os.MkdirAll(dir, 0o700)
	if err != nil {
		return "", err
	}

	file, err := os.OpenFile(filepath.Join(dir, filename), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}

	_, writeErr := file.Write(data)
	closeErr := file.Close()
	err = errors.Join(writeErr, closeErr)
	if err != nil {
		return "", errors.Join(err, os.Remove(file.Name()))
	}

	return file.Name(), nil
}

func CreateResumePDF(ctx context.Context, dbPool *sql.DB, jobID string) (string, error) {
	resume, err := New(dbPool).GetResume(ctx, jobID)
	if err != nil {
		return "", fmt.Errorf("failed to get resume %q: %w", jobID, err)
	}

	paths, err := resume.ToTempDirFiles()
	if err != nil {
		return "", fmt.Errorf("failed to export resume %q: %w", jobID, err)
	}

	return paths[1], nil
}

func CreateCoverLetterPDF(ctx context.Context, dbPool *sql.DB, jobID string) (string, error) {
	coverLetter, err := New(dbPool).GetCoverLetter(ctx, jobID)
	if err != nil {
		return "", fmt.Errorf("failed to get cover letter %q: %w", jobID, err)
	}

	paths, err := coverLetter.ToTempDirFiles()
	if err != nil {
		return "", fmt.Errorf("failed to export cover letter %q: %w", jobID, err)
	}

	return paths[1], nil
}
