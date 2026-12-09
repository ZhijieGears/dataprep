package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/own"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() { measure.Run("追加合并", own.PrepareMerge, own.Merge) }
