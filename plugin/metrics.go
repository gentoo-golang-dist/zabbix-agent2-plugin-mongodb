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

	uriParam      = "URI"
	userParam     = "User"
	passwordParam = "Password"

	databaseParam   = "Database"
	collectionParam = "Collection"

	directParam              = "Direct"
	authMechanismParam       = "AuthMechanism"
	authSourceParam          = "AuthSource"
	replicaSetParam          = "ReplicaSet"
	readPreferenceParam      = "ReadPreference"
	authMechanismScramSHA1   = "SCRAM-SHA-1"
	authMechanismScramSHA256 = "SCRAM-SHA-256"
	authMechanismX509        = "MONGODB-X509"
	defaultAuthSource        = "admin"
	externalAuthSource       = "$external"

	legacyPrimaryMode             = "PrimaryMode"
	legacyPrimaryPreferredMode    = "PrimaryPreferredMode"
	legacySecondaryMode           = "SecondaryMode"
	legacySecondaryPreferredMode  = "SecondaryPreferredMode"
	legacyNearestMode             = "NearestMode"
	currentPrimaryMode            = "primary"
	currentPrimaryPreferredMode   = "primaryPreferred"
	currentSecondaryMode          = "secondary"
	currentSecondaryPreferredMode = "secondaryPreferred"
	currentNearestMode            = "nearest"

	tlsConnectParam = "TLSConnect"
	tlsCAParam      = "TLSCAFile"
	tlsCertParam    = "TLSCertFile"
	tlsKeyParam     = "TLSKeyFile"

	connTimeoutParam = "ConnectionTimeout"
)

//nolint:gochecknoglobals // Go does not support constant maps.
var externalAuthMechanisms = map[string]struct{}{
	authMechanismX509: {},
}

func isExternalAuthMechanism(authMechanism string) bool {
	_, ok := externalAuthMechanisms[authMechanism]

	return ok
}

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
var allowedURISchemes = []string{
	"tcp", // this is legacy implementation to keep backwards compatibility.
	"mongodb",
	"mongodb+srv",
}

//nolint:gochecknoglobals // these variables are used as constants.
var (
	paramURI = metric.NewConnParam(uriParam, "URI to connect or session name.").
			WithDefault(handlers.UriDefaults.Scheme + "://localhost:" + handlers.UriDefaults.Port).
			WithSession().
			WithValidator(uri.URIValidator{
			Defaults:       handlers.UriDefaults,
			AllowedSchemes: allowedURISchemes,
		})

	paramUser = metric.NewConnParam(userParam, "MongoDB user.")

	paramPassword = metric.NewConnParam(passwordParam, "User's password.")

	paramDatabase = metric.NewParam(databaseParam, "Database name.").
			WithDefault("admin")

	paramCollection = metric.NewParam(collectionParam, "Collection name.").
			SetRequired()

	paramDirect = metric.NewSessionOnlyParam(directParam, "Direct connection.").
			WithDefault("false").
			WithValidator(metric.SetValidator{
			Set: []string{
				"",
				"true",
				"false",
			},
			CaseInsensitive: false,
		})

	paramAuthMechanism = metric.NewSessionOnlyParam(authMechanismParam, "Auth mechanism.").
				WithDefault("").
				WithValidator(metric.SetValidator{
			Set: []string{
				"",
				authMechanismScramSHA1,
				authMechanismScramSHA256,
				authMechanismX509,
			},
			CaseInsensitive: false,
		})

	paramAuthSource = metric.NewSessionOnlyParam(authSourceParam, "Auth mechanism.").
			WithDefault(defaultAuthSource)

	paramReplicaSet = metric.NewSessionOnlyParam(replicaSetParam, "Replica set.").
			WithDefault("")

	paramReadPreference = metric.NewSessionOnlyParam(readPreferenceParam, "Read preferences.").
				WithDefault("").
				WithValidator(metric.SetValidator{
			Set: []string{
				"",
				legacyPrimaryMode,
				legacyPrimaryPreferredMode,
				legacySecondaryMode,
				legacySecondaryPreferredMode,
				legacyNearestMode,
				currentPrimaryMode,
				currentPrimaryPreferredMode,
				currentSecondaryMode,
				currentSecondaryPreferredMode,
				currentNearestMode,
			},
			CaseInsensitive: false,
		})

	paramTLSConnect = metric.NewSessionOnlyParam(tlsConnectParam, "DB connection encryption type.").
			WithDefault("")

	paramTLSCaFile = metric.NewSessionOnlyParam(tlsCAParam, "TLS ca file path.").
			WithDefault("")

	paramTLSCertFile = metric.NewSessionOnlyParam(tlsCertParam, "TLS cert file path.").
				WithDefault("")

	paramTLSKeyFile = metric.NewSessionOnlyParam(tlsKeyParam, "TLS key file path.").
			WithDefault("")

	paramConnTimeout = metric.NewSessionOnlyParam(connTimeoutParam, "Connection timeout.")
)

//nolint:gochecknoglobals // these variables are used as constants.
var (
	// Connection parameters that come first (before metric-specific params).
	// Parameter order matters for SDK parsing. Metric-specific parameters
	// (Database, Collection) must be positioned between connection parameters
	// and session configuration parameters to maintain compatibility with
	// the Zabbix metric parameter parser.
	connParams = []*metric.Param{
		paramURI,
		paramUser,
		paramPassword,
	}

	// configParams parameters that come after metric-specific params.
	configParams = []*metric.Param{
		paramDirect,
		paramAuthMechanism,
		paramAuthSource,
		paramReplicaSet,
		paramReadPreference,
		paramTLSConnect,
		paramTLSCaFile,
		paramTLSCertFile,
		paramTLSKeyFile,
		paramConnTimeout,
	}

	commonParams          = buildParams()
	collectionStatsParams = buildParams(paramDatabase, paramCollection)
	databaseStatsParams   = buildParams(paramDatabase)
)

// buildParams constructs a parameter list by inserting metric-specific parameters
// between connection and configuration parameters.
func buildParams(middle ...*metric.Param) []*metric.Param {
	params := make([]*metric.Param, 0, len(connParams)+len(middle)+len(configParams))
	params = append(params, connParams...)
	params = append(params, middle...)
	params = append(params, configParams...)

	return params
}

var metrics = metric.MetricSet{
	keyCollectionStats: metric.New(
		"Returns a variety of storage statistics for a given collection.",
		collectionStatsParams, // has more than common params.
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
		databaseStatsParams, // has more than common params.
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
