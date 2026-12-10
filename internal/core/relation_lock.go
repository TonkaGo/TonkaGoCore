package core

import (
	"hash/fnv"
	"strconv"
)

// RelationTargetLockKey identifies a target across processes and transactions.
func RelationTargetLockKey(kind string, id int64) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte("tonkago:relation-target:v1:"))
	_, _ = h.Write([]byte(kind))
	_, _ = h.Write([]byte(":"))
	_, _ = h.Write([]byte(strconv.FormatInt(id, 10)))
	return int64(h.Sum64())
}
