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
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.zabbix.com/plugin/mongodb/plugin/handlers"
	"golang.zabbix.com/sdk/errs"
)

const (
	disable    = "not_tls"
	require    = "required"
	verifyCa   = "verify_ca"
	verifyFull = "verify_full"
)

// MongoConn holds an active MongoDB session and its connection metadata.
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
