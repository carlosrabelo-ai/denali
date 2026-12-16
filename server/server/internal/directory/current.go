package directory

import "context"

// Current delegates directory operations to the currently active Directory provider.
type Current struct {
	Lookup func() Directory
}

func (c *Current) dir() (Directory, error) {
	if c == nil || c.Lookup == nil {
		return nil, ErrUnavailable
	}
	d := c.Lookup()
	if d == nil {
		return nil, ErrNotConfigured
	}
	return d, nil
}

// Enabled delegates to the active directory provider.
func (c *Current) Enabled(ctx context.Context, user string) (bool, error) {
	d, err := c.dir()
	if err != nil {
		return false, err
	}
	return d.Enabled(ctx, user)
}

// Authenticate delegates to the active directory provider.
func (c *Current) Authenticate(ctx context.Context, user, password string) error {
	d, err := c.dir()
	if err != nil {
		return err
	}
	return d.Authenticate(ctx, user, password)
}

// Ping delegates to the active directory provider.
func (c *Current) Ping(ctx context.Context) error {
	d, err := c.dir()
	if err != nil {
		return err
	}
	return d.Ping(ctx)
}

// Sync delegates to the active directory provider.
func (c *Current) Sync(ctx context.Context, group string) ([]Account, error) {
	d, err := c.dir()
	if err != nil {
		return nil, err
	}
	return d.Sync(ctx, group)
}
