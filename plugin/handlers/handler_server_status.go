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

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.zabbix.com/sdk/zbxerr"
)

const (
	serverStatusApplyField                  = "apply"
	serverStatusBufferField                 = "buffer"
	serverStatusCacheField                  = "cache"
	serverStatusConcurrentTransactionsField = "concurrentTransactions"
	serverStatusCountField                  = "count"
	serverStatusExecutionField              = "execution"
	serverStatusMaxSizeBytesField           = "maxSizeBytes"
	serverStatusMaximumPageSizeField        = "maximum page size at eviction"
	serverStatusMaximumPageSizeSeenField    = "maximum page size seen at eviction"
	serverStatusMetricsField                = "metrics"
	serverStatusPageEvictAttemptsField      = "page evict attempts by application threads"
	serverStatusPagesEvictedField           = "pages evicted by application threads"
	serverStatusQueuesField                 = "queues"
	serverStatusReplField                   = "repl"
	serverStatusSizeBytesField              = "sizeBytes"
	serverStatusWiredTigerField             = "wiredTiger"
	serverStatusWriteField                  = "write"
)

// ServerStatusHandler
// https://docs.mongodb.com/manual/reference/command/serverStatus/#dbcmd.serverStatus
func ServerStatusHandler(ctx context.Context, s Session, _ map[string]string) (any, error) {
	serverStatus := &bson.M{}
	err := s.DB("admin").Run(ctx,
		&bson.D{
			{
				Key:   "serverStatus",
				Value: 1,
			},
			{
				Key:   "recordStats",
				Value: 0,
			},
		},
		serverStatus,
	)

	if err != nil {
		return nil, zbxerr.ErrorCannotFetchData.Wrap(err)
	}

	addServerStatusCompatibilityFields(*serverStatus)

	jsonRes, err := json.Marshal(serverStatus)
	if err != nil {
		return nil, zbxerr.ErrorCannotMarshalJSON.Wrap(err)
	}

	return string(jsonRes), nil
}

func addServerStatusCompatibilityFields(serverStatus bson.M) {
	mergeMapAliases(
		serverStatus,
		[]string{serverStatusWiredTigerField, serverStatusConcurrentTransactionsField},
		[]string{serverStatusQueuesField, serverStatusExecutionField},
	)

	buffer, ok := mapAtPath(
		serverStatus,
		serverStatusMetricsField,
		serverStatusReplField,
		serverStatusBufferField,
	)
	if ok {
		for _, bufferField := range []string{serverStatusWriteField, serverStatusApplyField} {
			nestedBuffer, found := bsonMap(buffer[bufferField])
			if !found {
				nestedBuffer = bson.M{}
			}

			for _, field := range []string{
				serverStatusCountField,
				serverStatusMaxSizeBytesField,
				serverStatusSizeBytesField,
			} {
				copyFieldAliases(buffer, field, nestedBuffer, field)
			}

			if !found && len(nestedBuffer) != 0 {
				buffer[bufferField] = nestedBuffer
			}
		}
	}

	cache, ok := mapAtPath(serverStatus, serverStatusWiredTigerField, serverStatusCacheField)
	if ok {
		copyFieldAliases(
			cache,
			serverStatusMaximumPageSizeField,
			cache,
			serverStatusMaximumPageSizeSeenField,
		)
		copyFieldAliases(
			cache,
			serverStatusPagesEvictedField,
			cache,
			serverStatusPageEvictAttemptsField,
		)
	}
}

func mergeMapAliases(root bson.M, leftPath, rightPath []string) {
	left, leftFound := mapAtPath(root, leftPath...)
	right, rightFound := mapAtPath(root, rightPath...)

	if !leftFound && !rightFound {
		return
	}

	if !leftFound {
		left = ensureMapAtPath(root, leftPath...)
	}

	if !rightFound {
		right = ensureMapAtPath(root, rightPath...)
	}

	mergeMissingFields(left, right)
	mergeMissingFields(right, left)
}

func mapAtPath(root bson.M, path ...string) (bson.M, bool) {
	current := root

	for _, field := range path {
		next, ok := bsonMap(current[field])
		if !ok {
			return nil, false
		}

		current[field] = next
		current = next
	}

	return current, true
}

func ensureMapAtPath(root bson.M, path ...string) bson.M {
	current := root

	for _, field := range path {
		next, ok := bsonMap(current[field])
		if !ok {
			next = bson.M{}
		}

		current[field] = next
		current = next
	}

	return current
}

func bsonMap(value any) (bson.M, bool) {
	switch object := value.(type) {
	case bson.M:
		return object, true
	case bson.D:
		converted := make(bson.M, len(object))
		for _, element := range object {
			converted[element.Key] = element.Value
		}

		return converted, true
	case map[string]any:
		return bson.M(object), true
	default:
		return nil, false
	}
}

func copyFieldAliases(left bson.M, leftField string, right bson.M, rightField string) {
	leftValue, leftFound := left[leftField]
	rightValue, rightFound := right[rightField]

	if !leftFound && rightFound {
		left[leftField] = cloneBSONValue(rightValue)
	}

	if !rightFound && leftFound {
		right[rightField] = cloneBSONValue(leftValue)
	}
}

func mergeMissingFields(destination, source bson.M) {
	for field, sourceValue := range source {
		destinationValue, found := destination[field]
		if !found {
			destination[field] = cloneBSONValue(sourceValue)

			continue
		}

		destinationMap, destinationOK := bsonMap(destinationValue)
		sourceMap, sourceOK := bsonMap(sourceValue)

		if destinationOK && sourceOK {
			destination[field] = destinationMap
			mergeMissingFields(destinationMap, sourceMap)
		}
	}
}

func cloneBSONValue(value any) any {
	switch typedValue := value.(type) {
	case bson.M:
		clone := make(bson.M, len(typedValue))
		for field, fieldValue := range typedValue {
			clone[field] = cloneBSONValue(fieldValue)
		}

		return clone
	case bson.D:
		clone := make(bson.M, len(typedValue))
		for _, element := range typedValue {
			clone[element.Key] = cloneBSONValue(element.Value)
		}

		return clone
	case map[string]any:
		clone := make(bson.M, len(typedValue))
		for field, fieldValue := range typedValue {
			clone[field] = cloneBSONValue(fieldValue)
		}

		return clone
	default:
		return value
	}
}
