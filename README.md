# MongoDB plugin
This plugin provides a native Zabbix solution to monitor MongoDB servers and clusters (document-based, distributed database).
It can monitor several MongoDB instances simultaneously, remotes or locals to the Zabbix Agent.
The plugin keeps connections in the opened state to reduce network
congestion, latency, CPU and memory usage. It is best for use in conjunction with the official
[MongoDB template.](https://git.zabbix.com/projects/ZBX/repos/zabbix/browse/templates/db/mongodb)
You can extend it or create your own template to cater specific needs.

## Requirements

* Zabbix Agent 2 version 6.0.0 or newer
* If building from source: Latest or second-latest stable Go version (see go.mod for exact version requirements)

## Supported versions

* MongoDB 4.2–8.0

This plugin uses the [MongoDB Go Driver v2](https://github.com/mongodb/mongo-go-driver), which requires MongoDB 4.2 or
newer. Consequently, this plugin version no longer supports MongoDB 2.6–4.0.

To monitor MongoDB 2.6–4.0, use an earlier plugin version. Earlier plugin versions support MongoDB 2.6–5.3 and can be
used with Zabbix Agent 2 version 6.0.0 or newer.

## Plugin setup
*Plugins.MongoDB.System.Path* variable needs to be set in Zabbix agent 2 configuration file with the path to the MongoDB
plugin executable. By default the variable is set in **plugin** configuration file *mongodb.conf* and then included in
the **agent** configuration file *zabbix_agent2.conf*.

For example:
You should add the following option to the **plugin** configuration file:

    Plugins.MongoDB.System.Path=/path/to/executable/mongodb

Then, the configuration file needs to be included in the main Zabbix agent 2 configuration file via the
*Include* command.

For example:
You should add the following option to the **plugin** configuration file:

    Include=/path/to/config/mongodb.conf

## Options
MongoDB plugin can be executed on its own with these parameters:
* *-h*, *--help* displays help message;
* *-V*, *--version* displays the plugin version and license information.

## Installation
Depending on your configuration you need to create a local read-only user in the admin database:
- *STANDALONE*: for each single MongoDB node;
- *REPLICASET*: create the user on the primary node of the replica set;
- *SHARDING*: for each shard in your cluster (just create the user on the primary node of the replica set).
  Also, create the same user on a mongos router. It will automatically spread to configuration servers.

```javascript
use admin

db.auth("admin", "<ADMIN_PASSWORD>")

db.createUser({
    "user": "zabbix",
    "pwd": "<PASSWORD>",
    "roles": [
        { role: "readAnyDatabase", db: "admin" },
        { role: "clusterMonitor", db: "admin" },
    ]
})
```

## Configuration
To configure plugins, use Zabbix agent configuration file.

**Plugins.MongoDB.KeepAlive** — sets the time for waiting before unused connections will be closed.  
*Default value:* 300 sec.  
*Limits:* 60-900

**Plugins.MongoDB.Timeout** — the amount of time to wait for a server to respond when connecting for the first time and on follow up
operations in the session.  

> The value is now *deprecated*, and used only for requests coming from Zabbix servers older than 7.0 version.

*Default value:* equals the global Timeout configuration parameter defined in Zabbix agent 2 configuration file.
*Limits:* 1-30

**Plugins.MongoDB.Sessions.<session_name>.Uri** — Uri to connect.
*Default value:* tcp://127.0.0.1:27017  
Such value is set to keep backwards compatibility with old configurations. Please, use `mongodb` or `mongodb+srv` shema.  
Accepted values: mongodb, mongodb+srv, and deprecated tcp

**Plugins.MongoDB.Sessions.<session_name>.User** — Username to send to MongoDB server.
*Default value:* empty

**Plugins.MongoDB.Sessions.<session_name>.Password** — Password to send to MongoDB server.
*Default value:* empty

**Plugins.MongoDB.Sessions.<session_name>.Direct** — Direct connection to MongoDB server. If set to true MongoDB Discovery features are unavailable.  
Is set to true by default if using deprecated tcp:// scheme.  
*Default value:* false  
Accepted values: false, true

**Plugins.MongoDB.Sessions.<session_name>.AuthMechanism** — Authentication method that is used to connect to MongoDB server. If nothing is provided will use SHA if username is provided, otherwise no authentication will be used.  
*Default value:* empty  
Accepted values: SCRAM-SHA-1, SCRAM-SHA-256, MONGODB-X509

**Plugins.MongoDB.Sessions.<session_name>.AuthSource** — Database that is used to authenticate connection to MongoDB server. Note: If you are using an external authentication method (like MONGODB-X509), this value is automatically set to "$external" and cannot be modified and will cause error if try to launch with any other parameter, agent will fail to start.  
*Default value:* admin

**Plugins.MongoDB.Sessions.<session_name>.ReplicaSet** — ReplicaSet that will be used by MongoDB server Discovery. Unavailable at Direct setting set to true, agent will fail to start. When mongodb+srv is used, this parameter can be overwritten by the according TXT record in DNS.
*Default value:* empty

**Plugins.MongoDB.Sessions.<session_name>.ReadPreference** — Connection order to nodes in ReplicaSet of MongoDB server. Determines the order of nodes for connection or fallback. Unavailable at Direct setting set to true, agent will fail to start.  
*Default value:* empty  
Accepted values: primary, primaryPreferred, secondary, secondaryPreferred, nearest, PrimaryMode, PrimaryPreferredMode, SecondaryMode, SecondaryPreferredMode, NearestMode

The values `primary`, `primaryPreferred`, `secondary`, `secondaryPreferred`, and `nearest` are preferred. Values ending in `Mode` are supported as legacy compatibility aliases.

**Plugins.MongoDB.Sessions.<session_name>.TLSConnect** — encryption type for MongoDB connection. If no value is provided, non TLS connection will be established.  
*Default value:* empty
Accepted values: required, verify_ca, verify_full

**Plugins.MongoDB.Sessions.<session_name>.TLSCAFile** — full pathname of a file containing the
top-level CA(s) certificates for MongoDB.
*Default value:* empty

**Plugins.MongoDB.Sessions.<session_name>.TLSCertFile** — full pathname of a file containing the MongoDB client certificate or certificate chain.
*Default value:* empty

**Plugins.MongoDB.Sessions.*.TLSKeyFile** — full pathname of a file containing the MongoDB client private key.
*Default value:* empty

**Plugins.MongoDB.Sessions.*.ConnectionTimeout** — Specifies the connection timeout for session.
*Default value:* equals the global Timeout configuration parameter defined in Zabbix agent 2

### Parameter Application Sequence

The plugin applies parameters in a specific priority order, which is important to understand to avoid confusion when configuring connections. The priority order from highest to lowest is:

1. **URI parameters** (highest priority) — If a parameter is specified in the URI (e.g., in the connection string), it will be used and will override any other configuration.

2. **Key parameters** — If a parameter is not present in the URI but is provided as a key parameter (e.g., username, password passed directly in the item key), it will be used.

3. **Session parameters** — If a parameter is not present in the URI or key parameters, the value from the named session configuration will be used.

4. **Default values** — If a parameter is not provided through URI, key parameters, or session configuration, the default value (either configured or hard-coded) will be used.

**Exception:** When using `mongodb+srv` scheme, the URI may retrieve parameters from a DNS TXT record. These TXT record parameters will **override all other** configurations (URI parameters, key parameters, and session parameters) as this is the expected behavior by the MongoDB driver.

**Examples:**

- If you specify `mongodb://user:password@127.0.0.1:27017/?authSource=admin` in the URI, the `authSource` parameter will be `admin`, even if the session configuration specifies a different `AuthSource`.

- If you specify `mongodb://127.0.0.1:27017` in the URI without username, but provide username as a key parameter or in session configuration, the key parameter will be used first, then the session parameter if key parameter is not present.

- If you use `mongodb+srv://mongodb.example.com`, parameters retrieved from the TXT DNS record will override any conflicting parameters from the session configuration or URI query string.

### Configuring connection
A connection can be configured using either keys' parameters or named sessions.

*Notes*:
* You can leave any connection parameter empty, a default hard-coded value will be used in such case:
  localhost:27017 without authentication.
* When using URI parameter with credentials (**full URI**), query parameters, special characters, or multiple hosts, wrap whole parameters content into single quotes (' ') and each parameter in double quotes (" "). That way given URI parameter will be parsed correctly.

You can pass the credentials by this:

      mongodb.ping[mongodb://user:password@127.0.0.1] — CORRECT
    
      mongodb.ping[mongodb://127.0.0.1,user,password] - CORRECT

* Currently, `mongodb`, `mongodb+srv` connections are supported. "tcp" option is left to keep backwards compatibility with older configurations".

These are examples of valid URIs:
- mongodb://127.0.0.1:27017
- mongodb+srv://example.com
- localhost

#### Using keys' parameters
The common parameters (later used as \<commonParams\>) for all keys are: [ConnString][,User][,Password].  
Where *ConnString* can be either a URI or session name.   
*ConnString* will be treated as a URI if no session with the given name are found.  
If you use *ConnString* as a session name, just skip the rest of the connection parameters.  
If provided *ConnString* has embedded parameters or any other configuration, it will override any other given key or any other setting in the session.

**Examples:**

*   Using a standard connection URI with embedded credentials (preferred):
    `mongodb.ping[mongodb://user:password@127.0.0.1]`
    `mongodb.ping[mongodb://@127.0.0.1, user, password]`

*   Using a named session (configured in `mongodb.conf`):
    `mongodb.ping[Prod]`

*   Using a simple URI without authentication or special characters:
    `mongodb.ping[mongodb://127.0.0.1]`

*   Using a legacy TCP URI with separate user and password parameters:
    `mongodb.ping[tcp://127.0.0.1:27017, user, password]`

*   Using a URI for a collection stats check (connString, user, password, database, collection):
    `mongodb.collection.stats[mongodb://127.0.0.1, user, password, admin, users]`

*   Using full URI with a replica set parameter (multiple hosts with query string must be quoted twice):
    `mongodb.ping['"mongodb://192.168.1.1:27017,192.168.1.2:27017,192.168.1.3:27017/?replicaSet=rs0"']`

*   Using full URI with query parameters (authentication source and connection timeout must be quoted twice):
    `mongodb.ping['"mongodb://user:password@127.0.0.1:27017/?authSource=admin&connectTimeoutMS=300"']`

*   Using full URI with query parameters (multiple hosts, tls and X509 must be quoted):
    `mongodb.ping['"mongodb://mongodb.example.com,another.mongodb.example.com:27017,some.mongodb.example.com:27018/?tls=true&tlsCAFile=certs/ca.pem&tlsCertificateKeyFile=certs/client.pem&authMechanism=MONGODB-X509&authSource=$external"']`

*   Using a URI with mongodb+srv parameters which would get hosts from DNS SRV records and parameters from TXT record (mongodb+srv):
    `mongodb.ping[mongodb+srv://mongodb.example.com]`

#### Using named sessions
Named sessions allow you to define specific parameters for each MongoDB instance.
Currently, these are the supported parameters: Uri, User, Password, TLSConnect, TLSCAFile,
TLSCertFile and TLSKeyFile.  
**Warning**: if Uri parameter has any overlapping parameter set, then it will override parameters set by session or default and use ones that are given in the Uri.  
It's is a more secure way to store credentials compared to item keys or macros.

For example, if you have two MongoDB instances: "Prod" and "Test",
you should add the following options to the plugin configuration file:

    Plugins.MongoDB.Sessions.Prod.Uri=mongodb+srv://mongodb.prod
    Plugins.MongoDB.Sessions.Prod.ReplicaSet=rs0-prod
    Plugins.MongoDB.Sessions.Prod.AuthMechanism=MONGODB-X509
    Plugins.MongoDB.Sessions.Prod.TLSConnect=verify_full
    Plugins.MongoDB.Sessions.Prod.TLSCAFile=/path/to/ca_file
    Plugins.MongoDB.Sessions.Prod.TLSCertFile=/path/to/cert_file
    Plugins.MongoDB.Sessions.Prod.TLSKeyFile=/path/to/key_file
    Plugins.MongoDB.Sessions.Prod.ConnectionTimeout=10

    Plugins.MongoDB.Sessions.Test.Uri=mongodb://mongodb.local:27017
    Plugins.MongoDB.Sessions.Test.User=<UserForTest>
    Plugins.MongoDB.Sessions.Test.Password=<PasswordForTestEnvironment>
    Plugins.MongoDB.Sessions.Test.AuthMechanism=SCRAM-SHA-256
    Plugins.MongoDB.Sessions.Test.AuthSource=admin
    Plugins.MongoDB.Sessions.Test.ConnectionTimeout=30


Then, you will be able to use these names as the first parameter (ConnString) in keys instead of URIs.

For example:

    mongodb.ping[Prod]
    mongodb.ping[Test]

*Note*: sessions names are case-sensitive.

## Supported keys
**mongodb.collection.stats[\<commonParams\>[,database],collection]** — returns a variety of storage statistics for a given collection.  
*Parameters:*  
database — database name (default: admin).  
collection (required) — collection name.

**mongodb.cfg.discovery[\<commonParams\>]** — returns a list of discovered configuration servers. 

**mongodb.collections.discovery[\<commonParams\>]** — returns a list of discovered collections.

**mongodb.collections.usage[\<commonParams\>]** — returns usage statistics for collections.

**mongodb.connpool.stats[\<commonParams\>]** — returns the information regarding the open outgoing connections from the current database instance to other members of the sharded cluster or replica set.

**mongodb.db.stats[\<commonParams\>[,database]]** — returns statistics reflecting a given database system’s state.
*Parameters:*  
database — database name (default: admin).

**mongodb.db.discovery[\<commonParams\>]** — returns a list of discovered databases. 

**mongodb.jumbo_chunks.count[\<commonParams\>]** — returns a count of jumbo chunks.

**mongodb.oplog.stats[\<commonParams\>]** — returns the status of the replica set, using data polled from the oplog.

**mongodb.ping[\<commonParams\>]** — tests if a connection is alive or not.  
*Returns:*
- "1" if a connection is alive.
- "0" if a connection is broken (if there is any error presented including AUTH and configuration issues).

**mongodb.rs.config[\<commonParams\>]** — returns the current configuration of the replica set.

**mongodb.rs.status[\<commonParams\>]** — returns the status of the replica set - as seen by the member
where the method is run.

**mongodb.server.status[\<commonParams\>]** — returns the state of the database.

**mongodb.sh.discovery[\<commonParams\>]** — returns a list of discovered shards present in the cluster.

**mongodb.version[\<commonParams\>]** — returns database server version.

## Troubleshooting
The plugin uses logs of Zabbix agent. You can increase debugging level of Zabbix agent if you need more details about the current situation.
Set the *DebugLevel* configuration option to "5" (extended debugging) in order to turn on verbose log messages.
