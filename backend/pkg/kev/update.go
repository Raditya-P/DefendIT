package kev

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/sirupsen/logrus"
)

const (
	updateInterval  = 24 * time.Hour
	downloadTimeout = 2 * time.Minute
	// maxDownload is several times the size of the catalog, which holds about 2 MB.
	maxDownload = 16 << 20
	// clockSkew is how far ahead of the clock of this server a release may be dated. One dated
	// further ahead would keep out every catalog that follows it.
	clockSkew = 24 * time.Hour
)

// KeepCurrent loads the newest catalog from address now and once a day until ctx is done. A
// download that fails or cannot be trusted leaves the catalog in use. An empty address turns the
// downloads off.
func KeepCurrent(ctx context.Context, client *http.Client, address string) {
	installed().keepCurrent(ctx, client, address, updateInterval)
}

func (s *store) keepCurrent(ctx context.Context, client *http.Client, address string, interval time.Duration) {
	if address == "" {
		logrus.WithContext(ctx).WithField("catalog", s.current.Load().version).
			Info("downloads of the catalog of known exploited vulnerabilities are off")
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		replaced, err := s.refresh(ctx, client, address)
		if ctx.Err() != nil {
			return
		}
		logger := logrus.WithContext(ctx).WithField("catalog", s.current.Load().version)
		switch {
		case err != nil:
			logger.WithError(err).Warn("the catalog of known exploited vulnerabilities was not updated")
		case replaced:
			logger.Info("the catalog of known exploited vulnerabilities was updated")
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Refresh loads the catalog at address and reports whether it replaced the one in use.
func Refresh(ctx context.Context, client *http.Client, address string) (bool, error) {
	return installed().refresh(ctx, client, address)
}

func (s *store) refresh(ctx context.Context, client *http.Client, address string) (bool, error) {
	data, err := download(ctx, client, address)
	if err != nil {
		return false, err
	}
	next, err := parse(data)
	if err != nil {
		return false, fmt.Errorf("the downloaded catalog was refused: %w", err)
	}

	current := s.current.Load()
	switch {
	case next.released.Equal(current.released):
		return false, nil
	case next.released.Before(current.released):
		return false, fmt.Errorf("the downloaded catalog was refused: version %s is older than %s", next.version, current.version)
	case next.released.After(time.Now().Add(clockSkew)):
		return false, fmt.Errorf("the downloaded catalog was refused: version %s is dated in the future", next.version)
	case len(next.entries) < len(current.entries)*9/10:
		return false, fmt.Errorf("the downloaded catalog was refused: it holds %d entries, the one in use %d",
			len(next.entries), len(current.entries))
	}
	s.current.Store(next)
	return true, nil
}

func download(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("the address of the catalog cannot be used: %w", err)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("failed to download the catalog: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to download the catalog: the server answered %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxDownload+1))
	if err != nil {
		return nil, fmt.Errorf("failed to download the catalog: %w", err)
	}
	if len(data) > maxDownload {
		return nil, errors.New("the downloaded catalog was refused: it is larger than 16 MiB")
	}
	return data, nil
}
