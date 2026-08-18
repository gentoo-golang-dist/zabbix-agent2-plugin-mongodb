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
	"testing"

	"github.com/google/go-cmp/cmp"
	"go.mongodb.org/mongo-driver/v2/bson"
)

const localMemberName = "mongodb:27017"

func TestInjectExtendedMembersStats(t *testing.T) {
	t.Parallel()

	const (
		healthKey     = "health"
		memberNameKey = "name"
		optimeKey     = "optime"
		secondaryName = "mongodb-secondary:27017"
		stateKey      = "state"
	)

	tests := []struct {
		name    string
		members bson.A
		want    bson.A
	}{
		{
			name: "+primaryMemberProvidesLagReference",
			members: bson.A{
				bson.M{
					memberNameKey: localMemberName,
					healthKey:     float64(1),
					stateKey:      int32(statePrimary),
					optimeKey:     bson.M{"ts": bson.Timestamp{T: 100}},
				},
				bson.M{
					memberNameKey: secondaryName,
					healthKey:     float64(0),
					stateKey:      int32(stateSecondary),
					optimeKey:     bson.M{"ts": bson.Timestamp{T: 90}},
				},
			},
			want: bson.A{
				bson.M{
					memberNameKey:    localMemberName,
					healthKey:        float64(1),
					stateKey:         int32(statePrimary),
					optimeKey:        bson.M{"ts": bson.Timestamp{T: 100}},
					"lag":            0,
					"unhealthyNodes": []string{secondaryName},
					"unhealthyCount": 1,
					"totalNodes":     1,
				},
				bson.M{
					memberNameKey: secondaryName,
					healthKey:     float64(0),
					stateKey:      int32(stateSecondary),
					optimeKey:     bson.M{"ts": bson.Timestamp{T: 90}},
					"lag":         10,
				},
			},
		},
		{
			name: "+selfMemberProvidesStatsWithoutPrimary",
			members: bson.A{
				bson.M{
					memberNameKey: localMemberName,
					healthKey:     float64(1),
					stateKey:      int32(stateSecondary),
					"self":        true,
					optimeKey:     bson.M{"ts": bson.Timestamp{T: 100}},
				},
				bson.M{
					memberNameKey: secondaryName,
					healthKey:     float64(0),
					stateKey:      int32(stateSecondary),
					optimeKey:     bson.M{"ts": bson.Timestamp{T: 90}},
				},
			},
			want: bson.A{
				bson.M{
					memberNameKey:    localMemberName,
					healthKey:        float64(1),
					stateKey:         int32(stateSecondary),
					"self":           true,
					optimeKey:        bson.M{"ts": bson.Timestamp{T: 100}},
					"unhealthyNodes": []string{secondaryName},
					"unhealthyCount": 1,
					"totalNodes":     1,
				},
				bson.M{
					memberNameKey: secondaryName,
					healthKey:     float64(0),
					stateKey:      int32(stateSecondary),
					optimeKey:     bson.M{"ts": bson.Timestamp{T: 90}},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := injectExtendedMembersStats(tt.members)
			if err != nil {
				t.Fatalf("injectExtendedMembersStats() error = %s", err)
			}

			diff := cmp.Diff(tt.want, tt.members)
			if diff != "" {
				t.Errorf("injectExtendedMembersStats() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
