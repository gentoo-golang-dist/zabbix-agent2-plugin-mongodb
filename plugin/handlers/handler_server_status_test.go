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

	want = addServerStatusCompatibilityAliases(want)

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

func Test_addServerStatusCompatibilityAliases(t *testing.T) {
	t.Parallel()

	const (
		availableField                      = "available"
		currentValue                        = "current"
		currentOnlyField                    = "currentOnly"
		legacyValue                         = "legacy"
		legacyOnlyField                     = "legacyOnly"
		nativeField                         = "native"
		readField                           = "read"
		unrelatedNativeWiredTigerCacheField = "unrelated native WiredTiger cache field"
	)

	tests := []struct {
		name  string
		input bson.M
		want  bson.M
	}{
		{
			name: "legacy fields populate current aliases",
			input: bson.M{
				serverStatusWiredTigerField: bson.M{
					serverStatusCacheField: bson.M{
						serverStatusMaximumPageSizeSeenField: 10,
						serverStatusPagesEvictedField:        11,
						unrelatedNativeWiredTigerCacheField:  12,
					},
					serverStatusConcurrentTransactionsField: bson.M{
						readField: bson.M{availableField: 13},
					},
				},
				serverStatusMetricsField: bson.M{serverStatusReplField: bson.M{serverStatusBufferField: bson.M{
					serverStatusCountField: 14, serverStatusMaxSizeBytesField: 15, serverStatusSizeBytesField: 16,
				}}},
			},
			want: bson.M{
				serverStatusWiredTigerField: bson.M{
					serverStatusCacheField: bson.M{
						serverStatusMaximumPageSizeField:     10,
						serverStatusMaximumPageSizeSeenField: 10,
						serverStatusPageEvictAttemptsField:   11,
						serverStatusPagesEvictedField:        11,
						unrelatedNativeWiredTigerCacheField:  12,
					},
					serverStatusConcurrentTransactionsField: bson.M{
						readField: bson.M{availableField: 13},
					},
				},
				serverStatusQueuesField: bson.M{
					serverStatusExecutionField: bson.M{readField: bson.M{availableField: 13}},
				},
				serverStatusMetricsField: bson.M{serverStatusReplField: bson.M{serverStatusBufferField: bson.M{
					serverStatusCountField: 14, serverStatusMaxSizeBytesField: 15, serverStatusSizeBytesField: 16,
					serverStatusWriteField: bson.M{
						serverStatusCountField: 14, serverStatusMaxSizeBytesField: 15, serverStatusSizeBytesField: 16,
					},
				}}},
			},
		},
		{
			name: "current fields populate legacy aliases",
			input: bson.M{
				serverStatusQueuesField: bson.M{
					serverStatusExecutionField: bson.M{serverStatusWriteField: bson.M{availableField: 20}},
				},
				serverStatusWiredTigerField: bson.M{serverStatusCacheField: bson.M{
					serverStatusMaximumPageSizeSeenField: 21,
					serverStatusPageEvictAttemptsField:   22,
				}},
				serverStatusMetricsField: bson.M{serverStatusReplField: bson.M{serverStatusBufferField: bson.M{
					serverStatusApplyField: bson.M{serverStatusCountField: 23},
					serverStatusWriteField: bson.M{
						serverStatusCountField: 24, serverStatusMaxSizeBytesField: 25, serverStatusSizeBytesField: 26,
					},
				}}},
			},
			want: bson.M{
				serverStatusQueuesField: bson.M{
					serverStatusExecutionField: bson.M{serverStatusWriteField: bson.M{availableField: 20}},
				},
				serverStatusWiredTigerField: bson.M{
					serverStatusCacheField: bson.M{
						serverStatusMaximumPageSizeField:     21,
						serverStatusMaximumPageSizeSeenField: 21,
						serverStatusPageEvictAttemptsField:   22,
						serverStatusPagesEvictedField:        22,
					},
					serverStatusConcurrentTransactionsField: bson.M{
						serverStatusWriteField: bson.M{availableField: 20},
					},
				},
				serverStatusMetricsField: bson.M{serverStatusReplField: bson.M{serverStatusBufferField: bson.M{
					serverStatusApplyField: bson.M{serverStatusCountField: 23},
					serverStatusCountField: 24, serverStatusMaxSizeBytesField: 25, serverStatusSizeBytesField: 26,
					serverStatusWriteField: bson.M{
						serverStatusCountField: 24, serverStatusMaxSizeBytesField: 25, serverStatusSizeBytesField: 26,
					},
				}}},
			},
		},
		{
			name: "native values are not overwritten",
			input: bson.M{
				serverStatusWiredTigerField: bson.M{
					serverStatusCacheField: bson.M{
						serverStatusMaximumPageSizeField:     30,
						serverStatusMaximumPageSizeSeenField: 31,
						serverStatusPageEvictAttemptsField:   32,
						serverStatusPagesEvictedField:        33,
					},
					serverStatusConcurrentTransactionsField: bson.M{
						nativeField: legacyValue, legacyOnlyField: true,
					},
				},
				serverStatusQueuesField: bson.M{serverStatusExecutionField: bson.M{
					nativeField: currentValue, currentOnlyField: true,
				}},
				serverStatusMetricsField: bson.M{serverStatusReplField: bson.M{serverStatusBufferField: bson.M{
					serverStatusCountField: 34,
					serverStatusWriteField: bson.M{serverStatusCountField: 35},
				}}},
			},
			want: bson.M{
				serverStatusWiredTigerField: bson.M{
					serverStatusCacheField: bson.M{
						serverStatusMaximumPageSizeField:     30,
						serverStatusMaximumPageSizeSeenField: 31,
						serverStatusPageEvictAttemptsField:   32,
						serverStatusPagesEvictedField:        33,
					},
					serverStatusConcurrentTransactionsField: bson.M{
						nativeField: legacyValue, legacyOnlyField: true, currentOnlyField: true,
					},
				},
				serverStatusQueuesField: bson.M{serverStatusExecutionField: bson.M{
					nativeField: currentValue, currentOnlyField: true, legacyOnlyField: true,
				}},
				serverStatusMetricsField: bson.M{serverStatusReplField: bson.M{serverStatusBufferField: bson.M{
					serverStatusCountField: 34,
					serverStatusWriteField: bson.M{serverStatusCountField: 35},
				}}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := addServerStatusCompatibilityAliases(tt.input)

			diff := cmp.Diff(tt.want, got)
			if diff != "" {
				t.Errorf("addServerStatusCompatibilityAliases() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func Test_addReplicationBufferCompatibilityAliases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		inputBuffer bson.M
		wantBuffer  bson.M
	}{
		{
			name: "both current buffers are preserved",
			inputBuffer: bson.M{
				serverStatusApplyField: bson.M{
					serverStatusCountField: 23, serverStatusMaxSizeBytesField: 2048, serverStatusSizeBytesField: 111,
				},
				serverStatusWriteField: bson.M{
					serverStatusCountField: 24, serverStatusMaxSizeBytesField: 1024, serverStatusSizeBytesField: 222,
				},
			},
			wantBuffer: bson.M{
				serverStatusCountField: 24, serverStatusMaxSizeBytesField: 1024, serverStatusSizeBytesField: 222,
				serverStatusApplyField: bson.M{
					serverStatusCountField: 23, serverStatusMaxSizeBytesField: 2048, serverStatusSizeBytesField: 111,
				},
				serverStatusWriteField: bson.M{
					serverStatusCountField: 24, serverStatusMaxSizeBytesField: 1024, serverStatusSizeBytesField: 222,
				},
			},
		},
		{
			name: "legacy flat buffer populates only write buffer",
			inputBuffer: bson.M{
				serverStatusCountField: 14, serverStatusMaxSizeBytesField: 15, serverStatusSizeBytesField: 16,
			},
			wantBuffer: bson.M{
				serverStatusCountField: 14, serverStatusMaxSizeBytesField: 15, serverStatusSizeBytesField: 16,
				serverStatusWriteField: bson.M{
					serverStatusCountField: 14, serverStatusMaxSizeBytesField: 15, serverStatusSizeBytesField: 16,
				},
			},
		},
		{
			name: "partial apply buffer keeps its own fields only",
			inputBuffer: bson.M{
				serverStatusApplyField: bson.M{serverStatusCountField: 23},
				serverStatusWriteField: bson.M{
					serverStatusCountField: 24, serverStatusMaxSizeBytesField: 1024, serverStatusSizeBytesField: 222,
				},
			},
			wantBuffer: bson.M{
				serverStatusCountField: 24, serverStatusMaxSizeBytesField: 1024, serverStatusSizeBytesField: 222,
				serverStatusApplyField: bson.M{serverStatusCountField: 23},
				serverStatusWriteField: bson.M{
					serverStatusCountField: 24, serverStatusMaxSizeBytesField: 1024, serverStatusSizeBytesField: 222,
				},
			},
		},
		{
			name: "partial write buffer populates only reported legacy fields",
			inputBuffer: bson.M{
				serverStatusApplyField: bson.M{
					serverStatusCountField: 23, serverStatusMaxSizeBytesField: 2048, serverStatusSizeBytesField: 111,
				},
				serverStatusWriteField: bson.M{serverStatusCountField: 24},
			},
			wantBuffer: bson.M{
				serverStatusCountField: 24,
				serverStatusApplyField: bson.M{
					serverStatusCountField: 23, serverStatusMaxSizeBytesField: 2048, serverStatusSizeBytesField: 111,
				},
				serverStatusWriteField: bson.M{serverStatusCountField: 24},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			serverStatus := bson.M{
				serverStatusMetricsField: bson.M{
					serverStatusReplField: bson.M{
						serverStatusBufferField: tt.inputBuffer,
					},
				},
			}

			gotServerStatus := addReplicationBufferCompatibilityAliases(serverStatus)

			gotBuffer, ok := findDocumentAtPath(
				gotServerStatus,
				serverStatusMetricsField,
				serverStatusReplField,
				serverStatusBufferField,
			)
			if !ok {
				t.Fatal("addReplicationBufferCompatibilityAliases() removed the replication buffer")
			}

			diff := cmp.Diff(tt.wantBuffer, gotBuffer)
			if diff != "" {
				t.Errorf("addReplicationBufferCompatibilityAliases() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
