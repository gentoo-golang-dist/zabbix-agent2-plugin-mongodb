package handlers

import (
	"git.zabbix.com/ap/plugin-support/log"
	"git.zabbix.com/ap/plugin-support/uri"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	PingFailed = 0
	PingOk     = 1
)

var UriDefaults = &uri.Defaults{Scheme: "tcp", Port: "27017"}

var Logger log.Logger

type mongoTimestamp int64

// Session is an interface to access to the session struct.
type Session interface {
	DB(name string) Database
	DatabaseNames() (names []string, err error)
	GetMaxTimeMS() int64
	Ping() error
}

type Database interface {
	C(name string) Collection
	CollectionNames() (names []string, err error)
	Run(cmd, result interface{}) error
}

type Collection interface {
	Find(query interface{}, opts ...*options.FindOptions) (q Query, err error)
	FindOne(query interface{}, opts ...*options.FindOneOptions) Query
}

type Query interface {
	// All(ctx context.Context, results interface{}) error
	Count() (n int, err error)
	// Limit(n int) Query
	Get(result interface{}) error
	GetSingle(result interface{}) error
	// SetMaxTime(d time.Duration) Query
	// Sort(fields ...string) Query
}
