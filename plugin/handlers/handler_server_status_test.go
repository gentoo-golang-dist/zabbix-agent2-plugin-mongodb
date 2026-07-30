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
	"errors"
	"io/ioutil"
	"log"
	"testing"

	"github.com/google/go-cmp/cmp"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func Test_serverStatusHandler(t *testing.T) {
	var testData map[string]any

	jsonData, err := ioutil.ReadFile("testdata/serverStatus.json")
	if err != nil {
		log.Fatal(err)
	}

	err = json.Unmarshal(jsonData, &testData)
	if err != nil {
		log.Fatal(err)
	}

	wantValue := cloneBSONValue(testData)

	want, ok := wantValue.(bson.M)
	if !ok {
		t.Fatalf("cloneBSONValue() returned %T, want bson.M", wantValue)
	}

	addServerStatusCompatibilityFields(want)

	wantJSON, err := json.Marshal(want)
	if err != nil {
		log.Fatal(err)
	}

	mockSession := NewMockConn()
	db := mockSession.DB("admin")
	db.(*MockMongoDatabase).RunFunc = func(dbName, cmd string) ([]byte, error) {
		if cmd == "serverStatus" {
			return bson.Marshal(testData)
		}

		return nil, errors.New("no such cmd: " + cmd)
	}

	type args struct {
		s Session
	}

	tests := []struct {
		name    string
		args    args
		want    any
		wantErr error
	}{
		{
			name: "Must parse an output of \" + serverStatus + \"command",
			args: args{
				s: mockSession,
			},
			want:    string(wantJSON),
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ServerStatusHandler(context.Background(), tt.args.s, nil)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("serverStatusHandler() error = %v, wantErr %v", err, tt.wantErr)

				return
			}

			assertJSONEqual(t, got, tt.want)
		})
	}
}

//nolint:goconst // Repeated BSON fixture keys are clearer as literals.
func Test_addServerStatusCompatibilityFields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input bson.M
		want  bson.M
	}{
		{
			name: "legacy fields populate current aliases",
			input: bson.M{
				"wiredTiger": bson.M{
					"cache": bson.M{
						"maximum page size seen at eviction":      10,
						"pages evicted by application threads":    11,
						"unrelated native WiredTiger cache field": 12,
					},
					"concurrentTransactions": bson.M{"read": bson.M{"available": 13}},
				},
				"metrics": bson.M{"repl": bson.M{"buffer": bson.M{
					"count": 14, "maxSizeBytes": 15, "sizeBytes": 16,
				}}},
			},
			want: bson.M{
				"wiredTiger": bson.M{
					"cache": bson.M{
						"maximum page size at eviction":              10,
						"maximum page size seen at eviction":         10,
						"page evict attempts by application threads": 11,
						"pages evicted by application threads":       11,
						"unrelated native WiredTiger cache field":    12,
					},
					"concurrentTransactions": bson.M{"read": bson.M{"available": 13}},
				},
				"queues": bson.M{
					"execution": bson.M{"read": bson.M{"available": 13}},
				},
				"metrics": bson.M{"repl": bson.M{"buffer": bson.M{
					"count": 14, "maxSizeBytes": 15, "sizeBytes": 16,
					"apply": bson.M{"count": 14, "maxSizeBytes": 15, "sizeBytes": 16},
					"write": bson.M{"count": 14, "maxSizeBytes": 15, "sizeBytes": 16},
				}}},
			},
		},
		{
			name: "current fields populate legacy aliases",
			input: bson.M{
				"queues": bson.M{
					"execution": bson.M{"write": bson.M{"available": 20}},
				},
				"wiredTiger": bson.M{"cache": bson.M{
					"maximum page size seen at eviction":         21,
					"page evict attempts by application threads": 22,
				}},
				"metrics": bson.M{"repl": bson.M{"buffer": bson.M{
					"apply": bson.M{"count": 23},
					"write": bson.M{"count": 24, "maxSizeBytes": 25, "sizeBytes": 26},
				}}},
			},
			want: bson.M{
				"queues": bson.M{
					"execution": bson.M{"write": bson.M{"available": 20}},
				},
				"wiredTiger": bson.M{
					"cache": bson.M{
						"maximum page size at eviction":              21,
						"maximum page size seen at eviction":         21,
						"page evict attempts by application threads": 22,
						"pages evicted by application threads":       22,
					},
					"concurrentTransactions": bson.M{"write": bson.M{"available": 20}},
				},
				"metrics": bson.M{"repl": bson.M{"buffer": bson.M{
					"apply": bson.M{"count": 23, "maxSizeBytes": 25, "sizeBytes": 26},
					"count": 24, "maxSizeBytes": 25, "sizeBytes": 26,
					"write": bson.M{"count": 24, "maxSizeBytes": 25, "sizeBytes": 26},
				}}},
			},
		},
		{
			name: "native values are not overwritten",
			input: bson.M{
				"wiredTiger": bson.M{
					"cache": bson.M{
						"maximum page size at eviction":              30,
						"maximum page size seen at eviction":         31,
						"page evict attempts by application threads": 32,
						"pages evicted by application threads":       33,
					},
					"concurrentTransactions": bson.M{
						"native": "legacy", "legacyOnly": true,
					},
				},
				"queues": bson.M{"execution": bson.M{
					"native": "current", "currentOnly": true,
				}},
				"metrics": bson.M{"repl": bson.M{"buffer": bson.M{
					"count": 34,
					"write": bson.M{"count": 35},
				}}},
			},
			want: bson.M{
				"wiredTiger": bson.M{
					"cache": bson.M{
						"maximum page size at eviction":              30,
						"maximum page size seen at eviction":         31,
						"page evict attempts by application threads": 32,
						"pages evicted by application threads":       33,
					},
					"concurrentTransactions": bson.M{
						"native": "legacy", "legacyOnly": true, "currentOnly": true,
					},
				},
				"queues": bson.M{"execution": bson.M{
					"native": "current", "currentOnly": true, "legacyOnly": true,
				}},
				"metrics": bson.M{"repl": bson.M{"buffer": bson.M{
					"count": 34,
					"apply": bson.M{"count": 34},
					"write": bson.M{"count": 35},
				}}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			addServerStatusCompatibilityFields(tt.input)

			if diff := cmp.Diff(tt.want, tt.input); diff != "" {
				t.Errorf("addServerStatusCompatibilityFields() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
