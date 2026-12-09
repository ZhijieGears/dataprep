package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/sqlite"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() { measure.Run("追加合并", sqlite.PrepareMerge, sqlite.Append) }
