// Package browser manages Chrome sessions backed by a persistent profile.
package browser

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

var errBrowserNotFound = errors.New("chrome executable not found")

type Browser struct {
	Endpoint   string
	rodBrowser *rod.Browser
	stop       func() error
	lock       *os.File
	mu         sync.Mutex
}

func (b *Browser) NewPage() (*rod.Page, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.rodBrowser == nil {
		return nil, errors.New("browser is closed")
	}
	return b.rodBrowser.Page(proto.TargetCreateTarget{URL: "about:blank"})
}

func (b *Browser) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.lock == nil {
		return nil
	}
	var closeErr error
	if b.rodBrowser != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		closeErr = b.rodBrowser.Context(ctx).Close()
		b.rodBrowser = nil
	}
	if b.stop != nil {
		err := b.stop()
		if err != nil {
			return errors.Join(closeErr, err)
		}
		b.stop = nil
	}

	err := closeBrowserFile(b.lock)
	b.lock = nil
	return errors.Join(closeErr, err)
}

func New(ctx context.Context, headless bool) (_ *Browser, err error) {
	profile, err := loadProfile()
	if err != nil {
		return nil, err
	}
	lock, err := lockProfile(profile)
	if err != nil {
		return nil, err
	}
	session := &Browser{lock: lock}
	defer func() {
		if err != nil {
			err = errors.Join(err, session.Close())
		}
	}()

	err = ctx.Err()
	if err != nil {
		return nil, err
	}
	bin, found := launcher.LookPath()
	if !found {
		return nil, errBrowserNotFound
	}

	launch := launcher.New().UserDataDir(profile).Headless(headless).
		Leakless(false).Set("disable-background-mode").Set("window-size", "1440,1000").Bin(bin)

	var endpoint string
	endpoint, session.stop, err = launchBrowser(ctx, launch)
	if err != nil {
		return nil, err
	}

	rodBrowser := rod.New().NoDefaultDevice().ControlURL(endpoint).Context(ctx)
	err = rodBrowser.Connect()
	if err != nil {
		return nil, err
	}

	session.rodBrowser = rodBrowser
	session.Endpoint = endpoint
	return session, nil
}
