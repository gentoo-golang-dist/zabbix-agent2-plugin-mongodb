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

	"golang.zabbix.com/plugin/mongodb/plugin/handlers"
	"golang.zabbix.com/sdk/errs"
	"golang.zabbix.com/sdk/log"
	"golang.zabbix.com/sdk/metric"
	"golang.zabbix.com/sdk/plugin"
	"golang.zabbix.com/sdk/uri"
)

const (
	keyConfigDiscovery      = "mongodb.cfg.discovery"
	keyCollectionStats      = "mongodb.collection.stats"
	keyCollectionsDiscovery = "mongodb.collections.discovery"
	keyCollectionsUsage     = "mongodb.collections.usage"
	keyConnPoolStats        = "mongodb.connpool.stats"
	keyDatabaseStats        = "mongodb.db.stats"
	keyDatabasesDiscovery   = "mongodb.db.discovery"
	keyJumboChunks          = "mongodb.jumbo_chunks.count"
	keyOplogStats           = "mongodb.oplog.stats"
	keyPing                 = "mongodb.ping"
	keyReplSetConfig        = "mongodb.rs.config"
	keyReplSetStatus        = "mongodb.rs.status"
	keyServerStatus         = "mongodb.server.status"
	keyShardsDiscovery      = "mongodb.sh.discovery"
	keyVersion              = "mongodb.version"

	uriParam            = "URI"
	directParam         = "Direct"
	authMechanismParam  = "AuthMechanism"
	authSourceParam     = "AuthSource"
	replicaSetParam     = "ReplicaSet"
	readPreferenceParam = "ReadPreference"

	tlsConnectParam = "TLSConnect"
	tlsCAParam      = "TLSCAFile"
	tlsCertParam    = "TLSCertFile"
	tlsKeyParam     = "TLSKeyFile"
)

//nolint:gochecknoglobals // these variables are used as constants.
var metricHandlers = map[string]handlerFunc{
	keyCollectionStats:      handlers.CollectionStatsHandler,
	keyCollectionsDiscovery: handlers.CollectionsDiscoveryHandler,
	keyCollectionsUsage:     handlers.CollectionsUsageHandler,
	keyConfigDiscovery:      handlers.ConfigDiscoveryHandler,
	keyConnPoolStats:        handlers.ConnPoolStatsHandler,
	keyDatabaseStats:        handlers.DatabaseStatsHandler,
	keyDatabasesDiscovery:   handlers.DatabasesDiscoveryHandler,
	keyJumboChunks:          handlers.JumboChunksHandler,
	keyOplogStats:           handlers.OplogStatsHandler,
	keyPing:                 handlers.PingHandler,
	keyReplSetConfig:        handlers.ReplSetConfigHandler,
	keyReplSetStatus:        handlers.ReplSetStatusHandler,
	keyServerStatus:         handlers.ServerStatusHandler,
	keyShardsDiscovery:      handlers.ShardsDiscoveryHandler,
	keyVersion:              handlers.VersionHandler,
}

//nolint:gochecknoglobals // these variables are used as constants.
var (
	paramURI = metric.NewConnParam(uriParam, "URI to connect or session name.").
			WithDefault(handlers.UriDefaults.Scheme + "://localhost:" + handlers.UriDefaults.Port).
			WithSession().
			WithValidator(uri.URIValidator{
			Defaults:       handlers.UriDefaults,
			AllowedSchemes: []string{"tcp", "mongodb", "mongodb+srv"}, // tcp is legacy implementation
		})

	paramUser = metric.NewConnParam("User", "MongoDB user.")

	paramPassword = metric.NewConnParam("Password", "User's password.")

	paramDirect = metric.NewConnParam("Direct", "Direct connection.").
			WithDefault("false").
			WithValidator(metric.SetValidator{
			Set:             []string{"", "true", "false"},
			CaseInsensitive: false,
		})

	paramAuthMechanism = metric.NewConnParam("AuthMechanism", "Auth mechanism.").
				WithDefault("").
				WithValidator(metric.SetValidator{
			Set: []string{
				"",
				"SCRAM-SHA-1",
				"SCRAM-SHA-256",
				"MONGODB-X509",
			},
			CaseInsensitive: false,
		})

	paramAuthSource = metric.NewConnParam("AuthSource", "Auth mechanism.").
			WithDefault("admin")

	paramReplicaSet = metric.NewConnParam("ReplicaSet", "Replica set.").
			WithDefault("")

	paramReadPreference = metric.NewConnParam("ReadPreference", "Read preferences.").
				WithDefault("").
				WithValidator(metric.SetValidator{
			Set: []string{
				"",
				"PrimaryMode",
				"PrimaryPreferredMode",
				"SecondaryMode",
				"SecondaryPreferredMode",
				"SecondaryPreferredMode",
			},
			CaseInsensitive: false,
		})

	paramDatabase = metric.NewParam("Database", "Database name.").
			WithDefault("admin")

	paramCollection = metric.NewParam("Collection", "Collection name.").
			SetRequired()

	paramTLSConnect = metric.NewSessionOnlyParam(tlsConnectParam, "DB connection encryption type.").
			WithDefault("")

	paramTLSCaFile = metric.NewSessionOnlyParam(tlsCAParam, "TLS ca file path.").
			WithDefault("")

	paramTLSCertFile = metric.NewSessionOnlyParam(tlsCertParam, "TLS cert file path.").
				WithDefault("")

	paramTLSKeyFile = metric.NewSessionOnlyParam(tlsKeyParam, "TLS key file path.").
			WithDefault("")
)

// params that all metrics use.
//
//nolint:gochecknoglobals // used as a const.
var commonParams = []*metric.Param{
	paramURI,
	paramUser,
	paramPassword,
	paramDirect,
	paramAuthMechanism,
	paramAuthSource,
	paramReplicaSet,
	paramReadPreference,
	paramTLSConnect,
	paramTLSCaFile,
	paramTLSCertFile,
	paramTLSKeyFile,
}

var metrics = metric.MetricSet{
	keyCollectionStats: metric.New(
		"Returns a variety of storage statistics for a given collection.",
		append(commonParams, paramDatabase, paramCollection), // has more than common params
		false,
	),

	keyCollectionsDiscovery: metric.New(
		"Returns a list of discovered collections.",
		commonParams,
		false,
	),

	keyCollectionsUsage: metric.New(
		"Returns usage statistics for collections.",
		commonParams,
		false,
	),

	keyConfigDiscovery: metric.New(
		"Returns a list of discovered config servers.",
		commonParams,
		false,
	),

	keyConnPoolStats: metric.New(
		"Returns information regarding the open outgoing connections from the "+
			"current database instance to other members of the sharded cluster or replica set.",
		commonParams,
		false,
	),

	keyDatabaseStats: metric.New(
		"Returns statistics reflecting a given database system’s state.",
		append(commonParams, paramDatabase), // has more than common params
		false,
	),

	keyDatabasesDiscovery: metric.New(
		"Returns a list of discovered databases.",
		commonParams,
		false,
	),

	keyJumboChunks: metric.New(
		"Returns count of jumbo chunks.",
		commonParams,
		false,
	),

	keyOplogStats: metric.New(
		"Returns a status of the replica set, using data polled from the oplog.",
		commonParams,
		false,
	),

	keyPing: metric.New(
		"Test if connection is alive or not.",
		commonParams,
		false,
	),

	keyReplSetConfig: metric.New(
		"Returns a current configuration of the replica set.",
		commonParams,
		false,
	),

	keyReplSetStatus: metric.New(
		"Returns a replica set status from the point of view of the member "+
			"where the method is run.",
		commonParams,
		false,
	),

	keyServerStatus: metric.New(
		"Returns a database’s state.",
		commonParams,
		false,
	),

	keyShardsDiscovery: metric.New(
		"Returns a list of discovered shards present in the cluster.",
		commonParams,
		false,
	),

	keyVersion: metric.New(
		"Returns database version.",
		commonParams,
		false,
	),
}

// handlerFunc defines an interface must be implemented by handlers.
type handlerFunc func(ctx context.Context, s handlers.Session, params map[string]string) (any, error)

func init() { //todo remove init and global variable Impl
	err := log.Open(log.Console, log.Info, "", 0)
	if err != nil {
		panic(errs.Wrap(err, "failed to open log"))
	}

	Impl.Logger = log.New(Name)
	err = plugin.RegisterMetrics(&Impl, Name, metrics.List()...)
	if err != nil {
		panic(err)
	}
}

// getHandlerFunc returns a handlerFunc related to a given key.
func getHandlerFunc(key string) handlerFunc {
	return metricHandlers[key]
}
