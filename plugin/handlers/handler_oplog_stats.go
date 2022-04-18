/*
** Zabbix
** Copyright (C) 2001-2022 Zabbix SIA
**
** This program is free software; you can redistribute it and/or modify
** it under the terms of the GNU General Public License as published by
** the Free Software Foundation; either version 2 of the License, or
** (at your option) any later version.
**
** This program is distributed in the hope that it will be useful,
** but WITHOUT ANY WARRANTY; without even the implied warranty of
** MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
** GNU General Public License for more details.
**
** You should have received a copy of the GNU General Public License
** along with this program; if not, write to the Free Software
** Foundation, Inc., 51 Franklin Street, Fifth Floor, Boston, MA  02110-1301, USA.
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

const (
	sortAsc  = "$natural"
	sortDesc = "-$natural"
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
