package linkedin

import (
	"context"
	"errors"
	"time"

	"github.com/go-rod/rod"
	"github.com/r1resume/r1resume-cli/internal/browser"
)

const (
	authTimeout = 5 * time.Minute
	inspectAuth = `() => {
	const onLinkedIn = location.hostname === 'www.linkedin.com'
	const auth = onLinkedIn && (/^\/(uas\/login|login|checkpoint|signup|authwall)(\/|$)/.test(location.pathname) || !!document.querySelector('input[type="password"]'))
	const member = onLinkedIn && !!document.querySelector('nav a[href*="/messaging/"], header button[aria-label="Messaging"], header button[aria-label^="Messaging,"]')
	return { auth, signedIn: member && !auth }
}`
)

var errSignInRequired = errors.New("linkedin requires sign-in or verification")

func authenticateUser(ctx context.Context) (err error) {
	browser, err := browser.New(ctx, false)
	if err != nil {
		return err
	}

	defer func() {
		browserCloseErr := browser.Close()
		err = errors.Join(err, browserCloseErr)
	}()

	page, err := browser.NewPage()
	if err != nil {
		return err
	}

	page = page.Context(ctx)

	defer func() {
		pageCloseErr := page.Close()
		err = errors.Join(err, pageCloseErr)
	}()

	err = page.Navigate("https://www.linkedin.com/uas/login")
	if err != nil {
		return err
	}

	return waitForSignIn(page)
}

func waitForSignIn(page *rod.Page) error {
	ctx, cancel := context.WithTimeout(page.GetContext(), authTimeout)
	defer cancel()

	ticker := time.NewTicker(750 * time.Millisecond)
	defer ticker.Stop()

	for {
		result, err := page.Eval(inspectAuth)
		if err == nil && result.Value.Get("signedIn").Bool() {
			return nil
		}

		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-ticker.C:
		}
	}
}

func requireSignedIn(page *rod.Page) error {
	err := page.WaitLoad()
	if err != nil {
		return err
	}

	result, err := page.Eval(inspectAuth)
	if err != nil {
		return err
	}

	if !result.Value.Get("signedIn").Bool() {
		return errSignInRequired
	}

	return nil
}
