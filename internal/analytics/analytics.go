// Package analytics records core operations in the R1Resume PostHog project.
package analytics

import (
	"github.com/posthog/posthog-go"
	"github.com/r1resume/r1resume-cli/internal/config"
)

// This public project key is shared with the R1Resume web and mobile apps.
const projectKey = "phc_zw5KzieZWXeCLhrce3i7Qv9GxKgA3CkTULRMVdwPhSJY"

type Client struct {
	sdk       posthog.Client
	isEnabled bool
}

func NewClient() (*Client, error) {
	sdk, err := posthog.NewWithConfig(projectKey, posthog.Config{Endpoint: "https://eu.i.posthog.com"})
	if err != nil {
		return nil, err
	}

	isEnabled, err := config.Get("analytics.enabled")
	if err != nil {
		return nil, err
	}

	return &Client{
		sdk:       sdk,
		isEnabled: isEnabled == true,
	}, nil
}

func (c *Client) Capture(event string) {
	c.capture(event, posthog.Properties{"outcome": "success"})
}

func (c *Client) CaptureError(event string, err error) {
	if err == nil {
		return
	}

	c.capture(event, posthog.Properties{"outcome": "error", "error": err.Error()})
}

func (c *Client) capture(event string, properties posthog.Properties) {
	if !c.isEnabled {
		return
	}

	_ = c.sdk.Enqueue(posthog.Capture{
		DistinctId: "r1resume-cli",
		Event:      event,
		Properties: properties,
	})
}

func (c *Client) Close() {
	if c != nil && c.sdk != nil {
		_ = c.sdk.Close()
	}
}
