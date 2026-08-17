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

// compatibility layer consts.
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

	result := addServerStatusCompatibilityAliases(*serverStatus)

	jsonRes, err := json.Marshal(result)
	if err != nil {
		return nil, zbxerr.ErrorCannotMarshalJSON.Wrap(err)
	}

	return string(jsonRes), nil
}

// addServerStatusCompatibilityAliases exposes renamed fields under both old and new paths without overwriting native
// values.
func addServerStatusCompatibilityAliases(serverStatus bson.M) bson.M {
	serverStatus = addTransactionCompatibilityAliases(serverStatus)
	serverStatus = addReplicationBufferCompatibilityAliases(serverStatus)
	serverStatus = addWiredTigerCacheCompatibilityAliases(serverStatus)

	return serverStatus
}

func addTransactionCompatibilityAliases(serverStatus bson.M) bson.M {
	legacyTransactionsPath := []string{serverStatusWiredTigerField, serverStatusConcurrentTransactionsField}
	executionQueuesPath := []string{serverStatusQueuesField, serverStatusExecutionField}

	// Missing fields are copied recursively in both directions without overwriting existing values:
	//
	//	wiredTiger.concurrentTransactions.<field> <-> queues.execution.<field>
	return mergeDocumentAliases(
		serverStatus,
		legacyTransactionsPath,
		executionQueuesPath,
	)
}

func addReplicationBufferCompatibilityAliases(serverStatus bson.M) bson.M {
	bufferPath := []string{
		serverStatusMetricsField,
		serverStatusReplField,
		serverStatusBufferField,
	}

	bufferMetricFields := []string{
		serverStatusCountField,
		serverStatusMaxSizeBytesField,
		serverStatusSizeBytesField,
	}

	buffer, ok := findDocumentAtPath(serverStatus, bufferPath...)
	if !ok {
		return serverStatus
	}

	// The legacy flat metrics describe the write buffer. Missing fields are copied in both directions without
	// overwriting existing values:
	//
	//	buffer.<field> <-> buffer.write.<field>
	//
	// The apply buffer is a separate stage and remains unchanged.
	writeBuffer, found := asMutableDocument(buffer[serverStatusWriteField])
	if !found {
		writeBuffer = bson.M{}
	}

	for _, field := range bufferMetricFields {
		buffer = copyMissingField(buffer, field, writeBuffer, field)
		writeBuffer = copyMissingField(writeBuffer, field, buffer, field)
	}

	if found || len(writeBuffer) != 0 {
		buffer = setDocumentAtPath(buffer, writeBuffer, serverStatusWriteField)
	}

	return setDocumentAtPath(serverStatus, buffer, bufferPath...)
}

func addWiredTigerCacheCompatibilityAliases(serverStatus bson.M) bson.M {
	cachePath := []string{serverStatusWiredTigerField, serverStatusCacheField}

	cache, ok := findDocumentAtPath(serverStatus, cachePath...)
	if !ok {
		return serverStatus
	}

	// Each renamed cache field is copied in both directions only when the destination is missing:
	//
	//	maximum page size at eviction <-> maximum page size seen at eviction
	//	pages evicted by application threads <-> page evict attempts by application threads
	cache = copyFieldAlias(cache, serverStatusMaximumPageSizeField, serverStatusMaximumPageSizeSeenField)
	cache = copyFieldAlias(cache, serverStatusPagesEvictedField, serverStatusPageEvictAttemptsField)

	return setDocumentAtPath(serverStatus, cache, cachePath...)
}

func mergeDocumentAliases(root bson.M, leftPath, rightPath []string) bson.M {
	left, leftFound := findDocumentAtPath(root, leftPath...)
	right, rightFound := findDocumentAtPath(root, rightPath...)

	if !leftFound && !rightFound {
		return root
	}

	if !leftFound {
		left = bson.M{}
	}

	if !rightFound {
		right = bson.M{}
	}

	// Recursively copy missing right fields to the left, then missing left fields to the right. Values that were
	// originally present take precedence and are not overwritten.
	left = copyMissingFieldsRecursively(left, right)
	right = copyMissingFieldsRecursively(right, left)
	root = setDocumentAtPath(root, left, leftPath...)
	root = setDocumentAtPath(root, right, rightPath...)

	return root
}

func findDocumentAtPath(root bson.M, path ...string) (bson.M, bool) {
	current := root

	for _, field := range path {
		next, ok := asMutableDocument(current[field])
		if !ok {
			return nil, false
		}

		current = next
	}

	return current, true
}

func setDocumentAtPath(root, value bson.M, path ...string) bson.M {
	if len(path) == 0 {
		return value
	}

	child, ok := asMutableDocument(root[path[0]])
	if !ok {
		child = bson.M{}
	}

	root[path[0]] = setDocumentAtPath(child, value, path[1:]...)

	return root
}

func asMutableDocument(value any) (bson.M, bool) {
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

func copyFieldAlias(document bson.M, leftField, rightField string) bson.M {
	// Copy the fields in both directions when the destination is missing:
	//
	//	document.<leftField> <-> document.<rightField>
	//
	// Existing values take precedence.
	document = copyMissingField(document, leftField, document, rightField)

	return copyMissingField(document, rightField, document, leftField)
}

func copyMissingField(destination bson.M, destinationField string, source bson.M, sourceField string) bson.M {
	_, destinationFound := destination[destinationField]

	sourceValue, sourceFound := source[sourceField]
	if !destinationFound && sourceFound {
		destination[destinationField] = cloneBSONValue(sourceValue)
	}

	return destination
}

func copyMissingFieldsRecursively(destination, source bson.M) bson.M {
	for field, sourceValue := range source {
		destinationValue, found := destination[field]
		if !found {
			destination[field] = cloneBSONValue(sourceValue)

			continue
		}

		destinationMap, destinationOK := asMutableDocument(destinationValue)
		sourceMap, sourceOK := asMutableDocument(sourceValue)

		if destinationOK && sourceOK {
			destinationMap = copyMissingFieldsRecursively(destinationMap, sourceMap)
			destination[field] = destinationMap
		}
	}

	return destination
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
