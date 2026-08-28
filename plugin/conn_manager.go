/*
** Copyright (C) 2001-2026 Zabbix SIA
**
** This program is free software: you can redistribute it and/or modify it under the terms of
** the GNU Affero General Public License as published by the Free Software Foundation, version 3.
**
** This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY;
** without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
** See the GNU Affero General Public License for more details.
**
** You should have received a copy of the GNU Affero General Public License along with this program.
** If not, see <https://www.gnu.org/licenses/>.
**/

package plugin

import (
	"context"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"golang.zabbix.com/sdk/errs"
	"golang.zabbix.com/sdk/log"
	"golang.zabbix.com/sdk/tlsconfig"
	"golang.zabbix.com/sdk/uri"
)

const housekeeperInterval = 10 * time.Second

// ConnManager is thread-safe structure for manage connections.
type ConnManager struct {
	connectionsMu sync.Mutex
	connections   map[connKey]*MongoConn
	keepAlive     time.Duration
	Destroy       context.CancelFunc
	log           log.Logger
}

// NewConnManager initializes connManager structure and runs Go Routine that watches for unused connections.
func NewConnManager(
	keepAlive time.Duration,
	logger log.Logger,
) *ConnManager {
	ctx, cancel := context.WithCancel(context.Background())

	connMgr := &ConnManager{
		connections: make(map[connKey]*MongoConn),
		keepAlive:   keepAlive,
		Destroy:     cancel, // Destroy stops originated goroutines and close connections.
		log:         logger,
	}

	go connMgr.housekeeper(ctx)

	return connMgr
}

// GetConnection returns an existing connection or creates a new one.
func (c *ConnManager) GetConnection(
	connURI *uri.URI,
	params map[string]string,
	connectionTimeout int,
) (*MongoConn, error) {
	ck := newConnKey(connURI, params)

	conn := c.getConn(ck)
	if conn != nil {
		c.log.Tracef("connection found for host: %s", connURI.Host())

		return conn, nil
	}

	conn, err := c.create(ck, connectionTimeout)
	if err != nil {
		return nil, errs.Wrap(err, "failed to create new connection")
	}

	return c.setConn(ck, conn), nil
}

// getConn returns a connection with given uri if it exists and also updates
// lastTimeAccess, otherwise returns nil.
func (c *ConnManager) getConn(ck *connKey) *MongoConn {
	c.connectionsMu.Lock()
	defer c.connectionsMu.Unlock()

	conn, ok := c.connections[*ck]
	if !ok {
		return nil
	}

	conn.updateAccessTime()

	return conn
}

func (c *ConnManager) setConn(
	ck *connKey,
	conn *MongoConn,
) *MongoConn {
	c.connectionsMu.Lock()
	defer c.connectionsMu.Unlock()

	existingConn, ok := c.connections[*ck]
	if ok {
		err := closeSession(context.Background(), conn.session)
		if err != nil {
			c.log.Warningf("set conn session client clean-up failed: %s", err.Error())
		}

		c.log.Debugf("Closed unused connection: %s", ck.uri.Addr())

		return existingConn
	}

	c.connections[*ck] = conn

	return conn
}

// closeUnused closes each connection that has not been accessed at least within the keepalive interval.
func (c *ConnManager) closeUnused(ctx context.Context) {
	c.connectionsMu.Lock()
	defer c.connectionsMu.Unlock()

	for ck, conn := range c.connections {
		if time.Since(conn.lastTimeAccess) > c.keepAlive {
			err := closeSession(ctx, conn.session)
			if err != nil {
				c.log.Warningf("unused session client clean-up failed: %s", err.Error())
			}

			delete(c.connections, ck)
			c.log.Debugf("Closed unused connection: %s", ck.uri.Addr())
		}
	}
}

// closeAll closes all existed connections.
func (c *ConnManager) closeAll(ctx context.Context) {
	c.connectionsMu.Lock()
	for u, conn := range c.connections {
		err := closeSession(ctx, conn.session)
		if err != nil {
			c.log.Warningf("close all session client clean-up failed: %s", err.Error())
		}

		delete(c.connections, u)
	}
	c.connectionsMu.Unlock()
	c.log.Debugf("Closed all connections")
}

// housekeeper repeatedly checks for unused connections and close them.
func (c *ConnManager) housekeeper(ctx context.Context) {
	ticker := time.NewTicker(housekeeperInterval)

	for {
		select {
		case <-ctx.Done():
			ticker.Stop()
			c.closeAll(ctx)

			return
		case <-ticker.C:
			c.closeUnused(ctx)
		}
	}
}

// create creates a new connection with given credentials.
func (c *ConnManager) create(
	ck *connKey, connectionTimeout int,
) (*MongoConn, error) {
	opt, err := c.createOptions(ck, connectionTimeout)
	if err != nil {
		return nil, err
	}

	client, err := mongo.Connect(opt)
	if err != nil {
		cleanupErr := client.Disconnect(context.Background())
		if cleanupErr != nil {
			c.log.Errf("failed to disconnect mongo client after connection failure: %s", cleanupErr)
		}

		return nil, errs.Wrap(err, "failed to connect to mongo")
	}

	session, err := client.StartSession()
	if err != nil {
		c.log.Debugf("session start failed failed: %s", ck.uri.Addr())

		cleanupErr := client.Disconnect(context.Background())
		if cleanupErr != nil {
			c.log.Errf("failed to disconnect mongo client after start session failure: %s", cleanupErr)
		}

		return nil, errs.Wrap(err, "failed to start session")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(connectionTimeout)*time.Second)

	defer cancel()

	err = session.Client().Ping(ctx, readpref.Nearest())
	if err != nil {
		c.log.Debugf("session client ping failed: %s", ck.uri.Addr())

		cerr := closeSession(context.Background(), session)
		if cerr != nil {
			c.log.Warningf("session client ping clean-up failed: %s", cerr.Error())
		}

		return nil, errs.Wrap(err, "session client ping failed")
	}

	c.log.Debugf("Created new connection: %s", ck.uri.Addr())

	return &MongoConn{
		addr:           ck.uri.Addr(),
		lastTimeAccess: time.Now(),
		session:        session,
	}, nil
}

// createOptions creates mongo client options based on config file, given parameters and URI parameter.
func (c *ConnManager) createOptions(ck *connKey, connectionTimeout int) (*options.ClientOptions, error) {
	opt := options.Client().SetBSONOptions(&options.BSONOptions{
		DefaultDocumentM: true,
	})

	if ck.hasAuth() {
		creds := options.Credential{
			Username:      ck.uri.User(),
			Password:      ck.uri.Password(),
			AuthMechanism: ck.authMechanism,
			PasswordSet:   ck.uri.User() != "",
			AuthSource:    ck.authSource,
		}

		opt.SetAuth(creds)
	}

	err := c.applyConfigTLS(opt, ck)
	if err != nil {
		return nil, errs.Wrap(err, "failed to apply TLS configuration")
	}

	readPreference, err := readpref.New(ck.readPreference)
	if err != nil {
		c.log.Debugf(
			"failed to create read preference with mode %q: %s; falling back to primary",
			ck.readPreference,
			err,
		)

		readPreference = readpref.Primary()
	}

	opt.SetHosts([]string{ck.uri.Addr()}).
		SetConnectTimeout(time.Duration(connectionTimeout) * time.Second).
		SetServerSelectionTimeout(time.Duration(connectionTimeout) * time.Second).
		SetReplicaSet(ck.replicaSet).
		SetReadPreference(readPreference)

	switch ck.uri.Scheme() {
	// such switch case has been added to support old type of the configuration.
	// due to respect legacy implementation of direct being true by default
	// and tcp:// scheme being only one that is allowed, so we can make old configurations perfectly working.
	case "tcp":
		opt.SetDirect(true)

	case "mongodb", "mongodb+srv":
		opt.SetDirect(ck.direct)
		opt.ApplyURI(ck.rawURI)

		// have to do it after ApplyURI because mongodb+srv will always initialize empty tls config
		// even if it was set in the options.
		err = c.restoreTLSIfNeeded(opt, ck)
		if err != nil {
			return nil, errs.Wrap(err, "failed to restore TLS configuration")
		}

	default:
		return nil, errs.Errorf("unsupported URI scheme: %s", ck.uri.Scheme())
	}

	return opt, nil
}

func (*ConnManager) applyConfigTLS(opt *options.ClientOptions, ck *connKey) error {
	if ck.tlsConnect == string(tlsconfig.Disabled) {
		return nil
	}

	details, err := ck.createTLS()
	if err != nil {
		return err
	}

	tlsConfig, err := details.GetTLSConfig()
	if err != nil {
		return errs.Wrap(err, "failed to get TLS config")
	}

	opt.SetTLSConfig(tlsConfig)

	return nil
}

// Because mongo driver overrides TLS configuration created if scheme is "mongodb+srv", then need to reapply TLS
// from our configuration. There are 2 ways - either to modify given URI so the driver would parse TLS or to
// add TLS ourselves after mongo driver has trashed it if necessary, 2nd way was chosen.
// Since we have config priorities:
// default -> session -> uri params (highest), then if some tls configs were given in the uri, then
// we need to respect that mongo driver has trashed our config and do nothing.
//
// Need to restore TLS if ApplyURI override TLSConfig in options.ClientOptions. In that case need to set our TLS
// config parameters back to the TLS config.
func (*ConnManager) restoreTLSIfNeeded(opt *options.ClientOptions, ck *connKey) error {
	if ck.tlsConnect == string(tlsconfig.Disabled) {
		return nil
	}

	if uriHasExplicitTLS(ck.rawURI) {
		return nil
	}

	if opt.TLSConfig != nil && opt.TLSConfig.RootCAs != nil {
		return nil
	}

	details, err := ck.createTLS()
	if err != nil {
		return err
	}

	customTLS, err := details.GetTLSConfig()
	if err != nil {
		return errs.Wrap(err, "failed to get TLS config")
	}

	if opt.TLSConfig == nil {
		opt.SetTLSConfig(customTLS)

		return nil
	}

	opt.TLSConfig.RootCAs = customTLS.RootCAs
	opt.TLSConfig.Certificates = customTLS.Certificates
	opt.TLSConfig.InsecureSkipVerify = customTLS.InsecureSkipVerify

	return nil
}

func uriHasExplicitTLS(rawURI string) bool {
	return strings.Contains(rawURI, "tls=") ||
		strings.Contains(rawURI, "ssl=") ||
		strings.Contains(rawURI, "tlsCAFile=") ||
		strings.Contains(rawURI, "tlsCertificateKeyFile=") ||
		strings.Contains(rawURI, "tlsCertificateKeyFilePassword=")
}
