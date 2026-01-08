/*
** Copyright (C) 2001-2025 Zabbix SIA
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
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
	"golang.zabbix.com/plugin/mongodb/plugin/handlers"
	"golang.zabbix.com/sdk/errs"
	"golang.zabbix.com/sdk/log"
	"golang.zabbix.com/sdk/tlsconfig"
	"golang.zabbix.com/sdk/uri"
)

const (
	disable    = "not_tls"
	require    = "required"
	verifyCa   = "verify_ca"
	verifyFull = "verify_full"
)

type MongoConn struct {
	addr           string
	timeout        time.Duration
	lastTimeAccess time.Time
	session        mongo.Session
}

// MongoDatabase wraps a mgo.Database to embed methods in models.
type MongoDatabase struct {
	// *mgo.Database
	*mongo.Database
}

// MongoCollection wraps a mongo.Collection to embed methods in models.
type MongoCollection struct {
	*mongo.Collection
}

// Query is an interface to access to the query struct

// MongoQuery wraps a mgo.Query to embed methods in models.
type MongoQuery struct {
	*mongo.Cursor
	*mongo.SingleResult
}

// ConnManager is thread-safe structure for manage connections.
type ConnManager struct {
	connectionsMu sync.Mutex
	connections   map[connKey]*MongoConn
	keepAlive     time.Duration
	timeout       time.Duration
	Destroy       context.CancelFunc
	log           log.Logger
}

// DB shadows *mgo.DB to returns a Database interface instead of *mgo.Database.
func (conn *MongoConn) DB(name string) handlers.Database {
	conn.checkConnection()

	return &MongoDatabase{Database: conn.session.Client().Database(name)}
}

// DatabaseNames returns a list of database names.
func (conn *MongoConn) DatabaseNames(ctx context.Context) ([]string, error) {
	conn.checkConnection()

	names, err := conn.session.Client().
		ListDatabaseNames(ctx, bson.D{})
	if err != nil {
		return nil, errs.Wrap(err, "failed to list database names")
	}

	return names, nil
}

// Ping checks if connection is alive.
func (conn *MongoConn) Ping(ctx context.Context) error {
	Impl.Debugf("executing ping for address: %s", conn.addr)
	result := conn.session.Client().Database("admin").RunCommand(
		ctx,
		&bson.D{
			{Key: "ping", Value: 1},
		},
	)

	err := result.Err()
	if err != nil {
		Impl.Debugf("failed to ping database %s, %s", conn.addr, err.Error())

		return err
	}

	Impl.Debugf("ping successful for address: %s", conn.addr)

	return nil
}

func (conn *MongoConn) getTimeout() time.Duration {
	return conn.timeout
}

// C shadows *mongo.DB to returns a Database interface instead of *mgo.Database.
func (d *MongoDatabase) C(name string) handlers.Collection {
	return &MongoCollection{Collection: d.Collection(name)}
}

// CollectionNames lists collection names in a DB.
func (d *MongoDatabase) CollectionNames(ctx context.Context) ([]string, error) {
	//nolint:wrapcheck
	return d.Database.ListCollectionNames(ctx, bson.D{})
}

// Run shadows *mgo.DB to returns a Database interface instead of *mgo.Database.
func (d *MongoDatabase) Run(ctx context.Context, cmd, result any) error {
	//nolint:wrapcheck
	return d.Database.RunCommand(ctx, cmd).Decode(result)
}

// Collection is an interface to access to the collection struct.

// Find shadows *mgo.Collection to returns a Query interface instead of *mgo.Query.
func (c *MongoCollection) Find( //nolint:ireturn
	ctx context.Context,
	query any,
	opts ...*options.FindOptions,
) (handlers.Query, error) {
	cursor, err := c.Collection.Find(ctx, query, opts...)
	if err != nil {
		return nil, errs.Wrap(err, "failed to execute find query")
	}

	return &MongoQuery{Cursor: cursor}, nil
}

// FindOne shadows *mgo.Collection to returns a Query interface instead of *mgo.Query.
func (c *MongoCollection) FindOne( //nolint:ireturn
	ctx context.Context,
	query any,
	opts ...*options.FindOneOptions,
) handlers.Query {
	return &MongoQuery{
		SingleResult: c.Collection.FindOne(
			ctx,
			query,
			opts...),
	}
}

// Count the number of documents returned by query.
func (q *MongoQuery) Count(ctx context.Context) (int, error) {
	var in []any
	err := q.Cursor.All(ctx, &in)
	if err != nil {
		return 0, err
	}

	return len(in), nil
}

// Get retrieves documents returned by the cursors and stores them in the result.
func (q *MongoQuery) Get(ctx context.Context, result any) error {
	if q.Cursor.Err() != nil {
		return q.Cursor.Err()
	}

	//nolint:wrapcheck
	return q.Cursor.All(ctx, result)
}

// GetSingle retrieves single document and stores it in the result.
func (q *MongoQuery) GetSingle(result any) error {
	if q.SingleResult.Err() != nil {
		return q.SingleResult.Err()
	}

	return q.SingleResult.Decode(result)
}

// NewConnManager initializes connManager structure and runs Go Routine that watches for unused connections.
func NewConnManager(
	keepAlive, timeout, hkInterval time.Duration,
	logger log.Logger,
) *ConnManager {
	ctx, cancel := context.WithCancel(context.Background())

	connMgr := &ConnManager{
		connections: make(map[connKey]*MongoConn),
		keepAlive:   keepAlive,
		timeout:     timeout,
		Destroy:     cancel, // Destroy stops originated goroutines and close connections.
		log:         logger,
	}

	go connMgr.housekeeper(ctx, hkInterval)

	return connMgr
}

// GetConnection returns an existing connection or creates a new one.
func (c *ConnManager) GetConnection(
	connURI *uri.URI,
	params map[string]string,
) (*MongoConn, error) {
	ck := newConnKey(connURI, params)

	conn := c.getConn(ck)
	if conn != nil {
		c.log.Tracef("connection found for host: %s", connURI.Host())

		return conn, nil
	}

	conn, err := c.create(ck)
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
func (c *ConnManager) closeUnused() {
	c.connectionsMu.Lock()
	defer c.connectionsMu.Unlock()

	for ck, conn := range c.connections {
		if time.Since(conn.lastTimeAccess) > c.keepAlive {
			err := closeSession(context.Background(), conn.session)
			if err != nil {
				c.log.Warningf("unused session client clean-up failed: %s", err.Error())
			}

			delete(c.connections, ck)
			c.log.Debugf("Closed unused connection: %s", ck.uri.Addr())
		}
	}
}

// closeAll closes all existed connections.
func (c *ConnManager) closeAll() {
	c.connectionsMu.Lock()
	for uri, conn := range c.connections {
		err := closeSession(context.Background(), conn.session)
		if err != nil {
			c.log.Warningf("close all session client clean-up failed: %s", err.Error())
		}

		delete(c.connections, uri)
	}
	c.connectionsMu.Unlock()
	c.log.Debugf("Closed all connections")
}

// housekeeper repeatedly checks for unused connections and close them.
func (c *ConnManager) housekeeper(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)

	for {
		select {
		case <-ctx.Done():
			ticker.Stop()
			c.closeAll()

			return
		case <-ticker.C:
			c.closeUnused()
		}
	}
}

// create creates a new connection with given credentials.
func (c *ConnManager) create(
	ck *connKey,
) (*MongoConn, error) {
	opt, err := c.createOptions(ck)
	if err != nil {
		return nil, err
	}

	client, err := mongo.NewClient(opt)
	if err != nil {
		return nil, err
	}

	err = client.Connect(context.Background())
	if err != nil {
		return nil, err
	}

	session, err := client.StartSession()
	if err != nil {
		c.log.Debugf("session start failed failed: %s", ck.uri.Addr())

		cerr := closeSession(context.Background(), session)
		if cerr != nil {
			c.log.Warningf("session start clean-up failed: %s", cerr.Error())
		}

		return nil, err
	}

	err = session.Client().Ping(context.Background(), readpref.Nearest())
	if err != nil {
		c.log.Debugf("session client ping failed: %s", ck.uri.Addr())

		cerr := closeSession(context.Background(), session)
		if cerr != nil {
			c.log.Warningf("session client ping clean-up failed: %s", cerr.Error())
		}

		return nil, err
	}

	c.log.Debugf("Created new connection: %s", ck.uri.Addr())

	return &MongoConn{
		addr:           ck.uri.Addr(),
		timeout:        c.timeout,
		lastTimeAccess: time.Now(),
		session:        session,
	}, nil
}

// createOptions creates mongo client options based on config file, given parameters and URI parameter.
func (c *ConnManager) createOptions(ck *connKey) (*options.ClientOptions, error) {
	opt := options.Client()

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

	opt.SetHosts([]string{ck.uri.Addr()}).
		SetConnectTimeout(c.timeout).
		SetServerSelectionTimeout(c.timeout).
		SetReplicaSet(ck.replicaSet).
		SetReadPreference(ck.readPreference)

	switch ck.uri.Scheme() {
	// such switch case has been added to support old type of the configuration.
	// due to legacy implementation of direct being true by default and tcp:// scheme being only one that is allowed.
	case "tcp":
		opt.SetDirect(true)

	case "mongodb", "mongodb+srv":
		opt.SetDirect(ck.direct)
		opt.ApplyURI(ck.rawURI)

		// have to do it after ApplyURI because mongodb+srv will always initialize tls config even if it was given.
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

// need to restore tls if ApplyURI override TLSConfig in options.ClientOptions. In that case need to add our
// parameters back to the TLS config.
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

// updateAccessTime updates the last time a connection was accessed.
func (conn *MongoConn) updateAccessTime() {
	conn.lastTimeAccess = time.Now()
}

// checkConnection implements db reconnection.
func (conn *MongoConn) checkConnection() {
	if err := conn.Ping(context.Background()); err != nil {
		Impl.Errf("Failed to ping connection - %q", conn.addr)
		Impl.Debugf("Reconnect logic unimplemented")
	}
}

func closeSession(ctx context.Context, session mongo.Session) error {
	session.EndSession(ctx)

	err := session.Client().Disconnect(ctx)
	if err != nil {
		return errs.Wrapf(err, "failed to close session client connection")
	}

	return nil
}
