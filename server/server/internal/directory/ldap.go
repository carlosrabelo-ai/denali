package directory

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"

	"github.com/carlosrabelo/denali/server/server/internal/account"
)

const (
	accountDisabled = 0x0002
	defaultTimeout  = 5 * time.Second
)

// LDAP implements Directory against an Active Directory or LDAP v3 server.
type LDAP struct {
	URL          string
	BaseDN       string
	BindDN       string
	BindPassword string
	Domain       string
}

func disabled(uac string) bool {
	val, err := strconv.ParseUint(strings.TrimSpace(uac), 10, 64)
	if err != nil {
		return false
	}
	return val&accountDisabled != 0
}

func requestTimeout(ctx context.Context, fallback time.Duration) (time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return 0, context.DeadlineExceeded
		}
		return remaining, nil
	}
	return fallback, nil
}

func (d *LDAP) dial(ctx context.Context) (*ldap.Conn, error) {
	if d == nil || strings.TrimSpace(d.URL) == "" {
		return nil, ErrNotConfigured
	}
	timeout, err := requestTimeout(ctx, defaultTimeout)
	if err != nil {
		return nil, err
	}
	conn, err := ldap.DialURL(strings.TrimSpace(d.URL), ldap.DialWithDialer(&net.Dialer{Timeout: timeout}))
	if err != nil {
		return nil, err
	}
	conn.SetTimeout(timeout)
	return conn, nil
}

func (d *LDAP) open(ctx context.Context) (*ldap.Conn, error) {
	conn, err := d.dial(ctx)
	if err != nil {
		return nil, err
	}
	bindDN := strings.TrimSpace(d.BindDN)
	if bindDN != "" {
		if err := conn.Bind(bindDN, d.BindPassword); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

func (d *LDAP) find(conn *ldap.Conn, user string) (dn string, isDisabled bool, found bool, err error) {
	name := account.Name(user)
	if name == "" {
		return "", false, false, nil
	}
	req := ldap.NewSearchRequest(
		strings.TrimSpace(d.BaseDN),
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		1,
		0,
		false,
		fmt.Sprintf("(sAMAccountName=%s)", ldap.EscapeFilter(name)),
		[]string{"dn", "userAccountControl"},
		nil,
	)
	res, err := conn.Search(req)
	if err != nil {
		return "", false, false, err
	}
	if len(res.Entries) == 0 {
		return "", false, false, nil
	}
	entry := res.Entries[0]
	return entry.DN, disabled(entry.GetAttributeValue("userAccountControl")), true, nil
}

// Enabled checks whether user exists and is active in the directory.
func (d *LDAP) Enabled(ctx context.Context, user string) (bool, error) {
	if account.Name(user) == "" {
		return false, nil
	}
	conn, err := d.open(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = conn.Close() }()

	_, isDisabled, found, err := d.find(conn, user)
	if err != nil {
		return false, err
	}
	return found && !isDisabled, nil
}

// Authenticate verifies user credentials by binding against the directory server.
func (d *LDAP) Authenticate(ctx context.Context, user, password string) error {
	name := account.Name(user)
	if name == "" || strings.TrimSpace(password) == "" {
		return ErrCredentialsRefused
	}
	if d == nil || strings.TrimSpace(d.URL) == "" {
		return ErrNotConfigured
	}

	var bindTarget string
	if strings.TrimSpace(d.BaseDN) != "" {
		svcConn, err := d.open(ctx)
		if err != nil {
			return err
		}
		dn, isDisabled, found, searchErr := d.find(svcConn, name)
		_ = svcConn.Close()
		if searchErr != nil {
			return searchErr
		}
		if found {
			if isDisabled {
				return ErrCredentialsRefused
			}
			bindTarget = dn
		}
	}

	if bindTarget == "" {
		domain := strings.TrimSpace(d.Domain)
		if domain == "" {
			return ErrCredentialsRefused
		}
		bindTarget = name + "@" + domain
	}

	userConn, err := d.dial(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = userConn.Close() }()

	if err := userConn.Bind(bindTarget, password); err != nil {
		return ErrCredentialsRefused
	}
	return nil
}

// Ping verifies connectivity and service-account bind against the LDAP server.
func (d *LDAP) Ping(ctx context.Context) error {
	conn, err := d.open(ctx)
	if err != nil {
		return err
	}
	return conn.Close()
}
