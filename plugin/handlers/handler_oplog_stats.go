/*
** Zabbix
** Copyright 2001-2022 Zabbix SIA
**
** Licensed under the Apache License, Version 2.0 (the "License");
** you may not use this file except in compliance with the License.
** You may obtain a copy of the License at
**
**     http://www.apache.org/licenses/LICENSE-2.0
**
** Unless required by applicable law or agreed to in writing, software
** distributed under the License is distributed on an "AS IS" BASIS,
** WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
** See the License for the specific language governing permissions and
** limitations under the License.
**/

package handlers

import (
	"encoding/json"
	"fmt"
	"time"

	"git.zabbix.com/ap/plugin-support/zbxerr"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type oplogStats struct {
	TimeDiff int `json:"timediff"` // in seconds
}

type oplogEntry struct {
	Timestamp mongoTimestamp `bson:"ts"`
}

const (
	oplogReplicaSet  = "oplog.rs"    // the capped collection that holds the oplog for Replica Set Members
	oplogMasterSlave = "oplog.$main" // oplog for the master-slave configuration
)

var oplogQuery = bson.M{"ts": bson.M{"$exists": true}}

// oplogStatsHandler
// https://docs.mongodb.com/manual/reference/method/db.getReplicationInfo/index.html
func OplogStatsHandler(s Session, _ map[string]string) (interface{}, error) {
	var (
		stats           oplogStats
		opFirst, opLast oplogEntry
	)

	localDb := s.DB("local")

	findOptions := options.FindOne()
	findOptions.SetMaxTime(time.Duration(s.GetMaxTimeMS()) * time.Millisecond)

	for _, collection := range []string{oplogReplicaSet, oplogMasterSlave} {
		findOptions.SetSort(bson.D{{Key: sortAsc, Value: 1}})

		err := localDb.C(collection).FindOne(oplogQuery, findOptions).GetSingle(&opFirst)
		if err != nil {
			if err == mongo.ErrNoDocuments {
				continue
			}

			return nil, zbxerr.ErrorCannotFetchData.Wrap(fmt.Errorf("failed to decode result: %v", err))
		}

		findOptions.SetSort(bson.D{{Key: sortDesc, Value: 1}})

		err = localDb.C(collection).FindOne(oplogQuery, findOptions).GetSingle(&opLast)
		if err != nil {
			if err == mongo.ErrNoDocuments {
				continue
			}

			return nil, zbxerr.ErrorCannotFetchData.Wrap(fmt.Errorf("failed to decode result: %v", err))
		}

		break
	}

	// BSON has a special timestamp type for internal MongoDB use and is not associated with the regular Date type.
	// This internal timestamp type is a 64 bit value where:
	// the most significant 32 bits are a time_t value (seconds since the Unix epoch)
	// the least significant 32 bits are an incrementing ordinal for operations within a given second.
	stats.TimeDiff = int(opLast.Timestamp>>32 - opFirst.Timestamp>>32)

	jsonRes, err := json.Marshal(stats)
	if err != nil {
		return nil, zbxerr.ErrorCannotMarshalJSON.Wrap(err)
	}

	return string(jsonRes), nil
}
