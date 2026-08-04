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

package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.zabbix.com/sdk/errs"
	"golang.zabbix.com/sdk/zbxerr"
)

const (
	statePrimary   = 1
	stateSecondary = 2
)

const nodeHealthy = 1

type Member struct {
	health int
	optime int
	state  int
	name   string
	ptr    bson.M
}

func parseMembers(raw bson.A) ([]Member, int, error) {
	members := make([]Member, 0, len(raw))
	primaryIndex := -1

	for index, m := range raw {
		memberDocument, ok := m.(bson.M)
		if !ok {
			return nil, -1, errs.New(fmt.Sprintf(
				"replica set member at index %d has type %T, expected bson.M",
				index,
				m,
			))
		}

		member, err := parseMember(memberDocument)
		if err != nil {
			return nil, -1, errs.New(fmt.Sprintf(
				"failed to parse replica set member at index %d: %s",
				index,
				err,
			))
		}

		members = append(members, member)
		if member.state == statePrimary {
			primaryIndex = len(members) - 1
		}
	}

	if len(members) == 0 {
		return nil, -1, errs.New("replica set status contains no members")
	}

	return members, primaryIndex, nil
}

func parseMember(raw bson.M) (Member, error) {
	var member Member

	name, ok := raw["name"].(string)
	if !ok {
		return member, errs.New(fmt.Sprintf(
			`field "name" has type %T, expected string`,
			raw["name"],
		))
	}

	health, ok := raw["health"].(float64)
	if !ok {
		return member, errs.New(fmt.Sprintf(
			`field "health" has type %T, expected float64`,
			raw["health"],
		))
	}

	optime, ok := raw["optime"].(bson.M)
	if !ok {
		return member, errs.New(fmt.Sprintf(
			`field "optime" has type %T, expected bson.M`,
			raw["optime"],
		))
	}

	timestamp, ok := optime["ts"].(bson.Timestamp)
	if !ok {
		return member, errs.New(fmt.Sprintf(
			`field "optime.ts" has type %T, expected bson.Timestamp`,
			optime["ts"],
		))
	}

	state, ok := raw["state"].(int32)
	if !ok {
		return member, errs.New(fmt.Sprintf(
			`field "state" has type %T, expected int32`,
			raw["state"],
		))
	}

	member.name = name
	member.health = int(health)
	member.optime = int(time.Unix(int64(timestamp.T), 0).Unix())
	member.state = int(state)
	member.ptr = raw

	return member, nil
}

func injectExtendedMembersStats(raw bson.A) error {
	members, primaryIndex, err := parseMembers(raw)
	if err != nil {
		return err
	}

	unhealthyNodes := []string{}

	for _, node := range members {
		if primaryIndex >= 0 {
			node.ptr["lag"] = members[primaryIndex].optime - node.optime
		}

		if node.state == stateSecondary && node.health != nodeHealthy {
			unhealthyNodes = append(unhealthyNodes, node.name)
		}
	}

	statsIndex := primaryIndex
	if statsIndex < 0 {
		statsIndex = 0

		for index, member := range members {
			self, ok := member.ptr["self"].(bool)
			if ok && self {
				statsIndex = index

				break
			}
		}
	}

	members[statsIndex].ptr["unhealthyNodes"] = unhealthyNodes
	members[statsIndex].ptr["unhealthyCount"] = len(unhealthyNodes)
	members[statsIndex].ptr["totalNodes"] = len(members) - 1

	return nil
}

// ReplSetStatusHandler
// https://docs.mongodb.com/manual/reference/command/replSetGetStatus/index.html
func ReplSetStatusHandler(ctx context.Context, s Session, _ map[string]string) (any, error) {
	var replSetGetStatus bson.M

	err := s.DB("admin").Run(
		ctx,
		&bson.D{
			{
				Key:   "replSetGetStatus",
				Value: 1,
			},
		},
		&replSetGetStatus,
	)

	if err != nil {
		if strings.Contains(err.Error(), "not running with --replSet") {
			return "{}", nil
		}

		return nil, zbxerr.ErrorCannotFetchData.Wrap(err)
	}

	members, ok := replSetGetStatus["members"].(bson.A)
	if !ok {
		return nil, errs.WrapConst(
			errs.New(`field "members" is missing or is not a BSON array`),
			zbxerr.ErrorCannotParseResult,
		)
	}

	err = injectExtendedMembersStats(members)
	if err != nil {
		return nil, errs.WrapConst(err, zbxerr.ErrorCannotParseResult)
	}

	jsonRes, err := json.Marshal(replSetGetStatus)
	if err != nil {
		return nil, zbxerr.ErrorCannotMarshalJSON.Wrap(err)
	}

	return string(jsonRes), nil
}
