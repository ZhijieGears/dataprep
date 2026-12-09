package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/golars"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() { measure.Run("追加合并", golars.PrepareMerge, golars.Append) }
