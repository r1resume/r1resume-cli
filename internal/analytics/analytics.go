// Package analytics records core operations in the configured PostHog project.
package analytics

import (
	"github.com/posthog/posthog-go"
	"github.com/r1resume/r1resume-cli/internal/config"
)

var projectKey string

type Client struct {
	sdk posthog.Client
}

func NewClient() (*Client, error) {
	isEnabled, err := config.Get("analytics.enabled")
	if err != nil {
		return nil, err
	}

	if isEnabled != true || projectKey == "" {
		return &Client{}, nil
	}

	sdk, err := posthog.NewWithConfig(projectKey, posthog.Config{Endpoint: "https://eu.i.posthog.com"})
	if err != nil {
		return nil, err
	}

	return &Client{sdk: sdk}, nil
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
	if c.sdk == nil {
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
